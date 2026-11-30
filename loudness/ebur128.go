package loudness

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

const (
	absThreshold  = 0x1.f791ec6e1d5b7p-24
	channels      = 2
	kOffset       = -0x1.61cac083126e9p-1
	log10eTimes10 = 0x1.15f2ced384f28p+2
	relativeGate  = 0.1
	scale         = 1.0 / 32768
)

// ! meter is the mode-I ebur128_state of LoudnessAnalyzer (libebur128 1.0.x block list).
type meter struct {
	audio   [channels][]float64
	energys []float64
	k       kFilter
	needed  int
	per100  int
	pos     int
	v       [channels][5]float64
}

func newMeter(sr int) (*meter, error) {
	k, err := kWeighting(sr)
	if err != nil {
		return nil, err
	}
	per100 := (sr + 5) / 10
	m := &meter{k: k, needed: 4 * per100, per100: per100}
	for c := range m.audio {
		m.audio[c] = make([]float64, 4*per100)
	}
	return m, nil
}

// ! add is LoudnessAnalyzer::addBuffer -> ebur128_add_frames_float: filter up to the next 100 ms
// ! boundary, then measure the 400 ms ring buffer as one gating block.
func (m *meter) add(l, r []float32) {
	for len(l) > 0 {
		if len(l) < m.needed {
			m.filter(l, r)
			m.pos += len(l)
			m.needed -= len(l)
			return
		}
		n := m.needed
		m.filter(l[:n], r[:n])
		l, r = l[n:], r[n:]
		m.pos += n
		m.gate()
		m.needed = m.per100
		if m.pos == len(m.audio[0]) {
			m.pos = 0
		}
	}
}

func (m *meter) filter(l, r []float32) {
	k := &m.k
	for c, src := range [channels][]float32{l, r} {
		v := &m.v[c]
		v1, v2, v3, v4 := v[1], v[2], v[3], v[4]
		out := m.audio[c][m.pos : m.pos+len(src)]
		for i, s := range src {
			t := float64(k.a[1] * v1)
			t = fp.FMA(v2, k.a[2], t)
			t = fp.FMA(v3, k.a[3], t)
			t = fp.FMA(v4, k.a[4], t)
			v0 := float64(float64(s)*scale) - t
			y := float64(k.b[0] * v0)
			y = fp.FMA(k.b[1], v1, y)
			y = fp.FMA(k.b[2], v2, y)
			y = fp.FMA(k.b[3], v3, y)
			out[i] = fp.FMA(k.b[4], v4, y)
			v1, v2, v3, v4 = v0, v1, v2, v3
		}
		v[0], v[1], v[2], v[3], v[4] = v1, flushTiny(v1), flushTiny(v2), flushTiny(v3), flushTiny(v4)
	}
}

func flushTiny(x float64) float64 {
	if math.Abs(x) < 0x1p-1022 {
		return 0
	}
	return x
}

// ! gate is ebur128_calc_gating_block over the whole ring buffer (audio_data_frames equals the
// ! 400 ms block for mode I), frames in index order, channel sums fused.
func (m *meter) gate() {
	var sum float64
	for c := range m.audio {
		var cs float64
		for _, y := range m.audio[c] {
			cs = fp.FMA(y, y, cs)
		}
		sum = cs + sum
	}
	e := sum / float64(len(m.audio[0]))
	if e >= absThreshold {
		m.energys = append(m.energys, e)
	}
}

// ! loudness is ebur128_loudness_global on the block list, which libebur128 walks newest first.
func (m *meter) loudness() float64 {
	if len(m.energys) == 0 {
		return math.Inf(-1)
	}
	var sum float64
	for i := len(m.energys) - 1; i >= 0; i-- {
		sum = m.energys[i] + sum
	}
	rel := float64(relativeGate*sum) / float64(len(m.energys))
	var gated float64
	n := 0
	for i := len(m.energys) - 1; i >= 0; i-- {
		if e := m.energys[i]; e >= rel {
			gated = e + gated
			n++
		}
	}
	if n == 0 {
		return math.Inf(-1)
	}
	return fp.FMA(fp.Log(gated/float64(n)), log10eTimes10, kOffset)
}
