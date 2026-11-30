package ba2

import (
	"math"
	"math/bits"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

var qButter = float64(math.Float32frombits(0x3F3504F3))

// ! PcmReaderTemplate<Float2>::getStreamAt @102877c80 and CBeatAnalyzeThread::getStreamAt @1001570b4
func ToInt16Scale(x float32) int16 {
	v := float32(x * 32768.0)
	switch {
	case v != v:
		return -32768
	case v > 32767.0:
		return 32767
	case v < -32768.0:
		return -32768
	}
	return int16(fp.Fcvtzs32(float64(v)))
}

func InterleaveInt16(L, R []float32) []int16 {
	out := make([]int16, 2*len(L))
	for i := range L {
		out[2*i], out[2*i+1] = ToInt16Scale(L[i]), ToInt16Scale(R[i])
	}
	return out
}

func AnalyzerMono(pcm []int16, total int32) []float32 {
	m := make([]float32, total)
	for i := range m {
		l, r := float32(pcm[2*i]), float32(pcm[2*i+1])
		m[i] = float32((r + l) * 1.52587890625e-05)
	}
	return m
}

// ! b0, b1, b2, a0 (= 1), a1, a2
type iirStage [6]float64

// ! createLowPathFilter @101146950
func lpStage(fc, fs, q float64) iirStage {
	s, c := uba.AppleSincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	b0 := fp.Fmsub(c, 0.5, 0.5)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{float64(b0 * inv), fp.Fmsub(c, inv, inv), float64(b0 * inv), 1.0, float64(float64(c*-2.0) * inv), fp.Fmsub(alpha, inv, inv)}
}

// ! createHiPathFilter @101146844
func hpStage(fc, fs, q float64) iirStage {
	s, c := uba.AppleSincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	m := -(c + 1.0)
	h := fp.FMA(c, 0.5, 0.5)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{float64(h * inv), float64(m * inv), float64(h * inv), 1.0, float64(float64(c*-2.0) * inv), fp.Fmsub(alpha, inv, inv)}
}

// ! createBandPathFilterW @101146bf4
func bpwStage(fc, fs, bw float64) iirStage {
	w := uba.Omega(fc, fs)
	s, c := uba.AppleSincos(w)
	sh := uba.AppleSinh(uba.BandPassSinhArg(bw, w, s))
	alpha := float64(sh * s)
	nalpha := -float64(sh * s)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{float64(alpha * inv), 0.0, float64(nalpha * inv), 1.0, float64(float64(c*-2.0) * inv), fp.Fmsub(alpha, inv, inv)}
}

func bandFilters(sr int32) [6][]iirStage {
	fs := float64(float32(sr))
	q := qButter
	hp7900, lp7900 := hpStage(7900, fs, q), lpStage(7900, fs, q)
	lp283, hp283 := lpStage(283, fs, q), hpStage(283, fs, q)
	bp150 := bpwStage(150, fs, 1.5)
	return [6][]iirStage{
		{lp283, lp283},
		{bp150, bp150},
		{hp283, lp7900, hp283, lp7900},
		{hp7900, hp7900},
		nil, nil,
	}
}

type Options struct {
	BCreate   int32
	BpmHendou bool
	Varied    bool
}

type Inputs struct {
	Arg4      int32
	Arg5      int32
	Arg6      int32
	Beats     []BeatInfo
	BpmHendou bool
	NBands    int32
	PdataLow  []int16
	SR        int32
	Sensor    SensorResult
	Total     int32
	UBA       *uba.UnitBeatAdjust
	UEMEnv    []int16
	Varied    bool
}

// ! Analyzer::analyze @10117045c up to BeatInfoAnalyzer::analyze
func FrontEnd(pcm []int16, sr int32, opt Options) (*Inputs, error) {
	n := len(pcm) / 2
	total := int32(0)
	if n > 0 {
		total = int32(n - 1)
	}
	u, err := uba.Create(sr, total)
	if err != nil {
		return nil, err
	}
	in := pcm[:2*total]
	sens := BeatSensor(AnalyzerMono(in, total), sr, total)
	if !opt.Varied {
		u.FeedAnalyzerBlocks(in, total, sr)
	}
	a28 := int32(0x20)
	if opt.Varied {
		b := opt.BCreate
		if b > 3 && b%4 == 0 && bits.OnesCount32(uint32(b)) == 1 {
			a28 = b
		}
	}
	r := &Inputs{Arg4: 4, Beats: sens.Beats, BpmHendou: opt.BpmHendou, NBands: 6, PdataLow: u.F78, SR: sr,
		Sensor: sens, Total: total, UBA: u, Varied: opt.Varied}
	if a28 > 7 {
		r.Arg5, r.Arg6 = a28>>1, (a28>>1)-4
	}
	uem, err := NewUnitEnvelopeMaker(sr, total)
	if err != nil {
		return nil, err
	}
	uem.PutSample(in, total)
	r.UEMEnv = uem.F58
	return r, nil
}
