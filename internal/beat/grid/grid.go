package grid

import (
	"math"
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/dbn"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type Entry struct {
	BPM    int64
	Index  int64
	Msec   int64
	NumBar int64
	Pos    int64
}

// ! madmom::get_beat_list @0x102327b1c; nSamples is the analysed window length.
func GetBeatList(beats []dbn.Beat, nSamples int64, sampleRate int, beatsPerBar int) []Entry {
	v := append([]dbn.Beat(nil), beats...)

	if len(v) >= 2 {
		d := v[0].Time - v[1].Time
		t := v[0].Time + d
		bar := int(v[0].Num)
		var pre []dbn.Beat
		for t >= 0 {
			if bar < 2 {
				bar = beatsPerBar
			} else {
				bar--
			}
			pre = append(pre, dbn.Beat{Num: int32(bar), Time: t})
			t += d
		}
		for i, j := 0, len(pre)-1; i < j; i, j = i+1, j-1 {
			pre[i], pre[j] = pre[j], pre[i]
		}
		v = append(pre, v...)
	}

	n := len(v)
	out := make([]Entry, 0, n)
	for i := 0; i < n; i++ {
		t, bar := v[i].Time, int64(v[i].Num)
		msec := fp.Fcvtas64(float64(float32(t * 1000.0)))
		var bpmf float32
		if i > 0 {
			prev := out[i-1].Msec
			bpmf = float32(60000.0) / float32(float64(msec-prev))
			out[i-1].BPM = int64(fp.Fcvtzs32(float64(float32(bpmf * 100.0))))
			if i == n-1 {
				// ! from_json<float>
				bpmf = float32(float64(out[i-1].BPM))
			}
		}
		pos := int64(fp.Fcvtzs32(float64(float32(float32(float64(msec*int64(sampleRate))) * float32(0.001)))))
		out = append(out, Entry{BPM: int64(fp.Fcvtzs32(float64(bpmf))), Index: int64(i), Msec: msec, NumBar: bar, Pos: pos})
	}

	if len(out) > 1 {
		last := out[len(out)-1]
		idx, bpm, pos, bar := last.Index, last.BPM, last.Pos, last.NumBar
		step := pos - out[n-2].Pos
		p := pos + step
		invSR := 1.0 / float64(sampleRate)
		idx++
		for p < nSamples {
			// ! Msec scales by 100.0, not 1000.0, as at 0x102328414; unused downstream.
			msec := fp.Fcvtas64(float64(float64(float64(p)*100.0) * invSR))
			out = append(out, Entry{BPM: bpm, Index: idx, Msec: msec, NumBar: bar%int64(beatsPerBar) + 1, Pos: p})
			idx++
			bar++
			p += step
		}
	}
	return out
}

// ! nc::percentile<int>(values, pct, Axis::NONE, "linear") in double.
func PercentileLinear(values []int64, pct float64) float64 {
	a := make([]float64, len(values))
	for i, x := range values {
		a[i] = float64(x)
	}
	sort.Float64s(a)
	n := len(a)
	if n == 0 {
		panic("grid: percentile of empty array")
	}
	if math.Abs(pct) <= 0 {
		return a[0]
	}
	if math.Abs(pct-100.0) <= float64(math.Min(math.Abs(pct), 100.0)*0x1p-52) {
		return a[n-1]
	}
	p := float64(pct * 0.01)
	// ! fcvtmu, then csel lo: an unsigned clamp to n-2.
	i := int64(math.Floor(float64(p * float64(n-1))))
	if lim := uint32(n - 2); uint64(lim) < uint64(i) {
		i = int64(lim)
	}
	if n == 1 {
		// ! The formula below divides 0/0: default NaN.
		return math.Float64frombits(0x7ff8000000000000)
	}
	lo := float64(i) / float64(n-1)
	hi := float64(i+1) / float64(n-1)
	return float64(float64(float64(a[i+1]-a[i])*float64(p-lo))/float64(hi-lo)) + a[i]
}

// ! madmom::get_bpm @0x102328d48.
func GetBPM(list []Entry, useMedian bool) float64 {
	if len(list) == 0 {
		return 0
	}
	vals := make([]int64, len(list))
	for i, e := range list {
		vals[i] = e.BPM
	}
	if useMedian {
		return PercentileLinear(vals, 50.0)
	}
	s := 0.0
	for _, x := range vals {
		s += float64(x)
	}
	return s / float64(uint32(len(vals)))
}

type Result struct {
	BPM      int32
	BeatList []Entry
}

func AnalyzeResult(beats []dbn.Beat, nSamples int64, sampleRate int) Result {
	bl := GetBeatList(beats, nSamples, sampleRate, 4)
	return Result{BPM: fp.Fcvtzs32(GetBPM(bl, true)), BeatList: bl}
}

type BABeatInfo struct {
	BPM, Num, Pos int32
}

func BeatListToBA(r Result) ([]BABeatInfo, int32) {
	out := make([]BABeatInfo, len(r.BeatList))
	for i, e := range r.BeatList {
		out[i] = BABeatInfo{BPM: int32(e.BPM), Num: int32(e.NumBar), Pos: int32(e.Pos)}
	}
	return out, r.BPM
}

// ! BA_GetBeatPos_Focus: fcvtzs(f32(6e6f / interval) + 0.5f).
func FocusBPM(interval float32) int32 {
	q := float32(math.Inf(1))
	if interval != 0 {
		q = float32(6000000.0) / interval
	}
	return fp.Fcvtzs32(float64(q + float32(0.5)))
}
