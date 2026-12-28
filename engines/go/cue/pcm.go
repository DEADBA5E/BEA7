package cue

import (
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/bufpool"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/pcm"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/frontend"
	"github.com/DEADBA5E/DEADBEA7/fp"
)

const Rate = 22050

// ! juce::Interpolators::LagrangeTraits::valueAtOffset @0x10245e85c op by op in float32: the two
// ! fmadd and the fmsub are kept, every other product is rounded on its own.
func lagrange(h0, h1, h2, h3, h4, x float32) float32 {
	const third, quart = float32(0.33333334), float32(0.25)
	v3a, v3b := x+2, x-1
	v1a, v1b := 2-x, -1-x
	v2a, v2b := v3a, v1b
	v4a, v4b := float32(third*x), float32(quart*x)
	s6 := float32(x * 0.5)
	s16 := 1 - x
	s16 = fp.FMA32(x, s16, s16)
	s16 = fp.FMA32(s6, s16, s16)
	s16 = fp.Fmsub32(s6, s16, s16)
	s7 := float32(s16 * h2)
	v1b = v3b
	v16a, v16b := float32(0.6666667)-v4a, float32(0.5)-v4b
	v6a, v6b := s6, v4a
	v17a, v17b := v6a+float32(-0.5), v6b+float32(-0.33333334)
	v16a, v16b = float32(v17a*v16a), float32(v17b*v16b)
	v16a, v16b = float32(v16a*h1), float32(v16b*h0)
	v2a, v2b = float32(v2a*v16a), float32(v2b*v16b)
	v3a, v3b = v4a+float32(0.6666667), v4b+float32(0.5)
	v4a, v4b = v6a+float32(0.5), v6b+float32(0.33333334)
	v3a, v3b = float32(v3a*v4a), float32(v3b*v4b)
	v1a, v1b = float32(v1a*v3a), float32(v1b*v3b)
	v1a, v1b = float32(v1a*h3), float32(v1b*h4)
	v1a, v1b = v1a+v2a, v1b+v2b
	s2 := float32(0.5 * v1b)
	s1 := v1a + s2
	return fp.FMA32(s1, x, s7)
}

// ! CuePointPredictor::setData @0x101b65598: juce GenericInterpolator<Lagrange, 5>. The read index
// ! restarts in every block and is not bounded by the block; past the end the app reads its own
// ! buffer, emulated with zeros (counted in overread).
type resampler struct {
	hist     [5]float32
	idx      int
	overread int
	pos      float64
	ratio    float64
	sr       int
}

func newResampler(sr int) *resampler {
	return &resampler{pos: 1.0, ratio: float64(float64(sr) * 4.5351473922902495e-05), sr: sr}
}

func (r *resampler) feed(dst []float32, block []float32) []float32 {
	n := len(block)
	nout := int(fp.Fcvtzs64(float64(float64(n)*22050.0) / float64(r.sr)))
	j := 0
	for m := 0; m < nout; m++ {
		for r.pos >= 1.0 {
			v := float32(0)
			if j < n {
				v = float32(block[j] * 3.0517578e-05)
			} else {
				r.overread++
			}
			r.hist[r.idx] = v
			if r.idx == 4 {
				r.idx = 0
			} else {
				r.idx++
			}
			r.pos += -1.0
			j++
		}
		i := r.idx
		h := &r.hist
		dst = append(dst, lagrange(h[i], h[(i+1)%5], h[(i+2)%5], h[(i+3)%5], h[(i+4)%5], float32(r.pos)))
		r.pos += r.ratio
	}
	return dst
}

func resample22k(L, R []float32, sr int) ([]float32, int) {
	if sr < 1 {
		return nil, 0
	}
	mono := L
	if R != nil {
		mono = frontend.MonoMix(L, R)
	}
	rs := newResampler(sr)
	out := make([]float32, 0, len(L)/2+16)
	step := 2 * sr
	for a := 0; a < len(mono); a += step {
		out = rs.feed(out, mono[a:min(a+step, len(mono))])
	}
	return out, rs.overread
}

// ! CBeatAnalyzeThread::getStreamAt: the fed range is samples [0, length-1) of the reader's PCM
// ! through PcmReaderTemplate<Float2>::getStreamAt's int16 conversion.
func Fed(x []float32) []float32 {
	n := max(len(x)-1, 0)
	out := bufpool.GetF32(n)
	for i, v := range x[:n] {
		out[i] = float32(pcm.Sample(v))
	}
	return out
}
