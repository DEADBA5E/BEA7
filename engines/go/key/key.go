package key

import (
	"math"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/pcm"
)

type Beat struct {
	BeatInBar int
	Ms        int
	Tempo100  int
}

type Scan struct {
	Best0   int
	Chroma  [12]float32
	Hop     int
	Key     int
	Nfr     int
	Second  int
	Second0 int
	Top     int
	Top2    int
	Votes   []int
}

type Result struct {
	Cut        []float32
	Flag       bool
	Full       *Scan
	FullKey    int
	FullSecond int
	Key        int
	Nbuf       int
	Nseg       int
	Pitch      int
	PitchAcc   [13]float32
	Segments   [][2]int
	Step       int
}

// ! Analyzer::keyCodeScale -> KeyCodeScale @10114d07c (mode 1, dec 8)
func keyCodeScale(x []float32, sr int, sr8 float32, pitch int, seg, segidx int, kern *kcsKernels) *Scan {
	if segidx == 0 {
		kern.hop = kcsHop(len(x), sr8, seg)
		kern.build(sr8, float32(pitch))
	}
	hop := kern.hop
	ch, X2, nfr := kern.chroma(x, sr, sr8, hop)
	short := mul(sr8, 30) > float32(len(x))
	g := globalDecision(ch, short, tables1)
	var votes []int
	if nfr > 0 {
		votes = windowVotes(X2, nfr, hop, sr8, short)
	}
	key, second := arbitrate(g, votes)
	return &Scan{Best0: g.best0, Chroma: ch, Hop: hop, Key: key, Nfr: nfr, Second: second, Second0: g.second0,
		Top: g.top, Top2: g.top2, Votes: votes}
}

// ! getKey 0x101b22c94..0x101b22dd4 / 0x101b233b4: downbeats per key segment
func segmentStep(bpm, dur float32) int {
	if (bpm > 75 && bpm < 90 && dur > 240 && dur < 501) || (bpm >= 90 && bpm < 95 && dur > 210 && dur < 501) ||
		(bpm >= 119 && bpm <= 125 && dur > 360 && dur < 501) ||
		(bpm >= 125 && bpm <= 127 && dur > 405 && dur < 501) ||
		(bpm > 135 && bpm <= 140 && dur > 360 && dur < 501) {
		return 4
	}
	if !(bpm > 141) && dur < 501 {
		return 2
	}
	if !(bpm < 151) && !(dur >= 180) {
		return 2
	}
	if dur < 1200 {
		return 4
	}
	return 8
}

// ! analyzer::AnalyzeJobKey::getKey @101b22bf4
func GetKey(kp []float32, beats []Beat, bpm100, sr, total int) (*Result, error) {
	if _, ok := lpf0Tab[lpfKey{div: 4, sr: sr}]; !ok {
		return nil, errors.Newf("key: sample rate %d not supported", sr)
	}
	n := len(kp)
	nbeat := len(beats)
	bpm := mul(float32(bpm100), 0.01)
	fsr := float32(sr)
	dur := div(float32(total), fsr)
	step := segmentStep(bpm, dur)
	var kb []int32
	first := 0
	if nbeat > 0 {
		t := uint32(beats[0].BeatInBar - 2)
		if t <= 2 {
			first = 3 - int(t&0xffff)
		}
	}
	for i := first; i < nbeat; i += step {
		kb = append(kb, int32(uint32(beats[i].Ms)*uint32(sr/1000)))
	}
	if len(kb) == 0 {
		kb = []int32{0}
	}
	kb[0] = -1
	cnt := 0
	if nbeat > 0 {
		cnt = len(kb)
	}
	nseg := max(cnt, 2) - 1
	flag := nbeat > 0
	nbuf := n
	th := mul(fsr, f32bits(0x3edb851f))
	if th > float32(n) {
		flag = false
		a := mul(fsr, f32bits(0x3b99999a))
		v := th
		if a > float32(n) {
			v = mul(fsr, 0.1875)
		}
		nbuf = 0
		if n > 0 {
			nbuf = int(math.Ceil(float64(div(v, float32(n))))) * n
		}
	}
	sr8 := mul(fsr, 0.125)
	buf := make([]float32, max(nbuf, n, 1))
	if n > 0 {
		CutBeats(buf, kp, sr)
	}
	buf = buf[:nbuf]
	res := &Result{Cut: buf, Flag: flag, Nbuf: nbuf, Nseg: nseg, Step: step}
	segs := make([][2]int, nseg)
	kern := newKcsKernels()
	k1, k0 := 0, 0
	pitch := 0
	if nbuf > 0 {
		pitch, res.PitchAcc = PitchDetect(buf, sr8)
		res.Pitch = pitch
		r := keyCodeScale(buf, sr, sr8, pitch, 0, 0, kern)
		res.Full = r
		k1, k0 = r.Key, r.Second
		if !flag {
			segs[0] = [2]int{k1, k0}
		}
	}
	if flag && nseg > 0 {
		var prev int32
		off := 0
		s12 := mul(fsr, f32bits(0x3f09999a))
		s13 := mul(fsr, f32bits(0x3b99999a))
		s11 := mul(fsr, 0.1875)
		for k := 0; k < nseg; k++ {
			cur := kb[k+1]
			ln := int((cur - prev) / 8)
			if uint32(nbuf) < uint32(ln*4+off) {
				break
			}
			prev = cur
			seg := buf[off : off+ln]
			if s12 > float32(ln) {
				v := s12
				if s13 > float32(ln) {
					v = s11
				}
				rep := int(math.Ceil(float64(div(v, float32(ln)))))
				t := make([]float32, 0, rep*ln)
				for r := 0; r < rep; r++ {
					t = append(t, seg...)
				}
				seg = t
			}
			r := keyCodeScale(seg, sr, sr8, pitch, 1, k, kern)
			segs[k] = [2]int{r.Key, r.Second}
			res.Segments = append(res.Segments, segs[k])
			off += ln
		}
	}
	res.FullKey, res.FullSecond = k1, k0
	res.Key = Judge(k1, k0, nseg, flag, segs, bpm)
	return res, nil
}

func Analyze(p *pcm.PCM, beats []Beat, bpm100 int) (*Result, error) {
	kp, total := Feed(p.Data, p.Channels == 2, p.Length, p.SR)
	return GetKey(kp, beats, bpm100, p.SR, total)
}

func File(path string, beats []Beat, bpm100 int) (*Result, error) {
	p, err := pcm.DecodeFile(path)
	if err != nil {
		return nil, err
	}
	return Analyze(p, beats, bpm100)
}

var roots = [12]string{"A", "Bb", "B", "C", "Db", "D", "Eb", "E", "F", "F#", "G", "Ab"}

func Name(code int) string {
	if code < 0 || code > 23 {
		return "?"
	}
	if code >= 12 {
		return roots[code-12] + "m"
	}
	return roots[code]
}
