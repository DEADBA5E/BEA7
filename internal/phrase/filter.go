package phrase

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

type cfilter struct{ a1, a2, b0, b1, b2, s1, s2 float64 }

func prewarp(lm *libm, w, fs float64) float64 {
	t := fs + fs
	return float64(lm.tan(w/t) * t)
}

func make2(x0, x1, x2, x3, x4, x5, fs float64) cfilter {
	T := 1.0 / fs
	T2 := T * T
	A5 := float64(T2 * x5)
	T2x := T + T
	A4 := float64(T2x * x4)
	A3 := float64(x3 * 4.0)
	g := 1.0 / ((A4 + A3) + A5)
	N2 := float64(T2 * x2)
	N1 := float64(T2x * x1)
	N0 := float64(x0 * 4.0)
	g2 := g + g
	return cfilter{
		a1: g2 * (A5 - A3),
		a2: g * ((A3 - A4) + A5),
		b0: g * ((N1 + N0) + N2),
		b1: g2 * (N2 - N0),
		b2: g * ((N0 - N1) + N2),
	}
}

func make1(x0, x1, x2, x3, fs float64) cfilter {
	T := 1.0 / fs
	A3 := float64(T * x3)
	A2 := x2 + x2
	g := 1.0 / (A3 + A2)
	N1 := float64(T * x1)
	N0 := x0 + x0
	return cfilter{a1: g * (A3 - A2), b0: g * (N1 + N0), b1: g * (N1 - N0)}
}

func (f *cfilter) filter2(x, y []float64) {
	b0, b1, b2, a1, a2, s1, s2 := f.b0, f.b1, f.b2, f.a1, f.a2, f.s1, f.s2
	for i, xi := range x {
		yy := fp.FMA(xi, b0, s1)
		t := fp.FMA(xi, b1, s2)
		s1 = fp.FMA(-yy, a1, t)
		u := float64(yy * a2)
		s2 = fp.FMA(xi, b2, -u)
		y[i] = yy
	}
	f.s1, f.s2 = s1, s2
}

func (f *cfilter) filter1(x, y []float64) {
	b0, b1, a1, s := f.b0, f.b1, f.a1, f.s1
	for i, xi := range x {
		yy := fp.FMA(xi, b0, s)
		u := float64(yy * a1)
		s = fp.FMA(xi, b1, -u)
		y[i] = yy
	}
	f.s1 = s
}

func run2(x []float64, fs ...*cfilter) []float64 {
	y := make([]float64, len(x))
	if len(fs) == 0 {
		return y
	}
	fs[0].filter2(x, y)
	for _, f := range fs[1:] {
		f.filter2(y, y)
	}
	return y
}

func absInPlace(y []float64) {
	for i, v := range y {
		if v < 0 {
			y[i] = -v
		} else if v == 0 {
			y[i] = 0
		}
	}
}

const (
	b4a   = 1.8477590650225735
	b4b   = 0.7653668647301797
	sqrt2 = 1.4142135623730951
)

func designLP2(lm *libm, wc, fs float64) cfilter {
	w := prewarp(lm, wc, fs)
	return make2(0, 0, w*w, 1, w*sqrt2, w*w, fs)
}

func designHP2(lm *libm, wc, fs, c float64) cfilter {
	w := prewarp(lm, wc, fs)
	return make2(1, 0, 0, 1, w*c, w*w, fs)
}

func designLP1(lm *libm, wc, fs float64) cfilter {
	w := prewarp(lm, wc, fs)
	return make1(0, w, 1, w, fs)
}
