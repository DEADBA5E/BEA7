package waveform

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/fp"
)

var qButter = float64(math.Float32frombits(0x3f3504f3))

type iirStage struct {
	a1, a2, b0, b1, b2 float64
	x1, x2, y1, y2     float64
}

// ! createLowPathFilter @101146950
func lowPass(fc, fs, q float64) iirStage {
	s, c := fp.Sincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	b0 := fp.Fmsub(c, 0.5, 0.5)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{a1: float64(float64(c*-2.0) * inv), a2: fp.Fmsub(alpha, inv, inv),
		b0: float64(b0 * inv), b1: fp.Fmsub(c, inv, inv), b2: float64(b0 * inv)}
}

// ! createHiPathFilter @101146844
func highPass(fc, fs, q float64) iirStage {
	s, c := fp.Sincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	h := fp.FMA(c, 0.5, 0.5)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{a1: float64(float64(c*-2.0) * inv), a2: fp.Fmsub(alpha, inv, inv),
		b0: float64(h * inv), b1: float64(-(c + 1.0) * inv), b2: float64(h * inv)}
}

// ! createBandPathFilterQ @101146d28
func bandPassQ(fc, fs, q float64) iirStage {
	s, c := fp.Sincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{a1: float64(float64(c*-2.0) * inv), a2: fp.Fmsub(alpha, inv, inv),
		b0: float64(alpha * inv), b2: float64(-alpha * inv)}
}

// ! LoudViewMaker's own band-pass, BeatSensor bands 2 and 3 (doc/spec/05-ba2-frontend.md §5.2): two band-pass
// ! stages for low, high-pass, low-pass, high-pass, low-pass for mid, two high-pass stages for high. monoBands runs
// ! them as IirPassFilter::operate @101146e30 does: binary64 stages, binary32 in and out, then |·| as every caller does.
func monoBank(sr int) [8]iirStage {
	fs := float64(float32(sr))
	hp283, lp7900, hp7900 := highPass(283, fs, qButter), lowPass(7900, fs, qButter), highPass(7900, fs, qButter)
	bp := bandPassQ(150, fs, float64(float32(0.9)))
	return [8]iirStage{bp, bp, hp283, lp7900, hp283, lp7900, hp7900, hp7900}
}
