package waveform

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/fp"
)

var qButter = float64(math.Float32frombits(0x3f3504f3))

type iirStage struct {
	a1, a2, b0, b1, b2 float64
	x1, x2, y1, y2     float64
}

func (q *iirStage) step(x float64) float64 {
	t := float64(x * q.b0)
	t = fp.FMA(q.x1, q.b1, t)
	t = fp.FMA(q.x2, q.b2, t)
	u := float64(q.y1 * q.a1)
	u = fp.FMA(q.y2, q.a2, u)
	y := t - u
	q.x2, q.x1, q.y2, q.y1 = q.x1, x, q.y1, y
	return y
}

// ! IirPassFilter::operate @101146e30: binary64 stages, binary32 in and out, then |·| as every caller does.
type cascade []iirStage

func (c cascade) absRun2(in, out []float32) {
	p, q := c[0], c[1]
	out = out[:len(in)]
	for i, x := range in {
		out[i] = float32(math.Abs(float64(float32(q.step(p.step(float64(x)))))))
	}
	c[0], c[1] = p, q
}

func (c cascade) absRun4(in, out []float32) {
	p, q, u, v := c[0], c[1], c[2], c[3]
	out = out[:len(in)]
	for i, x := range in {
		out[i] = float32(math.Abs(float64(float32(v.step(u.step(q.step(p.step(float64(x)))))))))
	}
	c[0], c[1], c[2], c[3] = p, q, u, v
}

// ! createLowPathFilter @101146950
func lowPass(fc, fs, q float64) iirStage {
	s, c := uba.AppleSincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	b0 := fp.Fmsub(c, 0.5, 0.5)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{a1: float64(float64(c*-2.0) * inv), a2: fp.Fmsub(alpha, inv, inv),
		b0: float64(b0 * inv), b1: fp.Fmsub(c, inv, inv), b2: float64(b0 * inv)}
}

// ! createHiPathFilter @101146844
func highPass(fc, fs, q float64) iirStage {
	s, c := uba.AppleSincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	h := fp.FMA(c, 0.5, 0.5)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{a1: float64(float64(c*-2.0) * inv), a2: fp.Fmsub(alpha, inv, inv),
		b0: float64(h * inv), b1: float64(-(c + 1.0) * inv), b2: float64(h * inv)}
}

// ! createBandPathFilterQ @101146d28
func bandPassQ(fc, fs, q float64) iirStage {
	s, c := uba.AppleSincos(uba.Omega(fc, fs))
	alpha := s / (q + q)
	inv := 1.0 / (alpha + 1.0)
	return iirStage{a1: float64(float64(c*-2.0) * inv), a2: fp.Fmsub(alpha, inv, inv),
		b0: float64(alpha * inv), b2: float64(-alpha * inv)}
}

// ! LoudViewMaker's own band-pass, BeatSensor bands 2 and 3 (doc/spec/05-ba2-frontend.md §5.2): low, mid, high.
func monoFilters(sr int) [3]func(in, out []float32) {
	fs := float64(float32(sr))
	hp283, lp7900, hp7900 := highPass(283, fs, qButter), lowPass(7900, fs, qButter), highPass(7900, fs, qButter)
	bp := bandPassQ(150, fs, float64(float32(0.9)))
	return [3]func(in, out []float32){cascade{bp, bp}.absRun2, cascade{hp283, lp7900, hp283, lp7900}.absRun4,
		cascade{hp7900, hp7900}.absRun2}
}
