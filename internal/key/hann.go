package key

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

// ! BeatAnalyzer_2_0 hanning @10114a48c. Apple libm cos is not correctly rounded; cos64 (fdlibm) differs
// ! from it on a few inputs, none of which change a window value for n <= 16384 (libm_darwin_test.go).
func hanning(n int, w []float32) {
	if n < 1 {
		return
	}
	const twoPi = 6.283185307179586
	N1 := float64(n + 1)
	nv := n &^ 3
	step := twoPi / N1
	for i := 1; i <= nv; i++ {
		w[i-1] = float32(fp.FMA(-cos64(float64(float64(i)*step)), 0.5, 0.5))
	}
	inv := 1.0 / N1
	for i := nv + 1; i <= n; i++ {
		w[i-1] = float32(fp.FMA(-cos64(float64(float64(float64(i)*twoPi)*inv)), 0.5, 0.5))
	}
}

func cos64(x float64) float64 {
	const (
		invpio2 = 6.36619772367581382433e-01
		pio2_1  = 1.57079632673412561417e+00
		pio2_1t = 6.07710050650619224932e-11
		pio2_2  = 6.07710050630396597660e-11
		pio2_2t = 2.02226624879595063154e-21
		pio2_3  = 2.02226624871116645580e-21
		pio2_3t = 8.47842766036889956997e-32
	)
	ix := uint32(math.Float64bits(x)>>32) & 0x7fffffff
	if ix <= 0x3fe921fb {
		return kcos(x, 0)
	}
	t := math.Abs(x)
	n := int(float64(float64(t*invpio2) + 0.5))
	fn := float64(n)
	r := t - float64(fn*pio2_1)
	w := float64(fn * pio2_1t)
	j := int(ix >> 20)
	y0 := r - w
	if i := j - int((math.Float64bits(y0)>>52)&0x7ff); i > 16 {
		t2 := r
		w = float64(fn * pio2_2)
		r = t2 - w
		w = float64(fn*pio2_2t) - ((t2 - r) - w)
		y0 = r - w
		if i := j - int((math.Float64bits(y0)>>52)&0x7ff); i > 49 {
			t2 = r
			w = float64(fn * pio2_3)
			r = t2 - w
			w = float64(fn*pio2_3t) - ((t2 - r) - w)
			y0 = r - w
		}
	}
	y1 := (r - y0) - w
	if x < 0 {
		y0, y1, n = -y0, -y1, -n
	}
	switch n & 3 {
	case 0:
		return kcos(y0, y1)
	case 1:
		return -ksin(y0, y1)
	case 2:
		return -kcos(y0, y1)
	}
	return ksin(y0, y1)
}

func kcos(x, y float64) float64 {
	const (
		C1 = 4.16666666666666019037e-02
		C2 = -1.38888888888741095749e-03
		C3 = 2.48015872894767294178e-05
		C4 = -2.75573143513906633035e-07
		C5 = 2.08757232129817482790e-09
		C6 = -1.13596475577881948265e-11
	)
	z := float64(x * x)
	w := float64(z * z)
	r := float64(z*float64(C1+float64(z*float64(C2+float64(z*C3))))) +
		float64(float64(w*w)*float64(C4+float64(z*float64(C5+float64(z*C6)))))
	hz := float64(0.5 * z)
	w = 1.0 - hz
	return w + (((1.0 - w) - hz) + float64(float64(z*r)-float64(x*y)))
}

func ksin(x, y float64) float64 {
	const (
		S1 = -1.66666666666666324348e-01
		S2 = 8.33333333332248946124e-03
		S3 = -1.98412698298579493134e-04
		S4 = 2.75573137070700676789e-06
		S5 = -2.50507602534068634195e-08
		S6 = 1.58969099521155010221e-10
	)
	z := float64(x * x)
	w := float64(z * z)
	r := S2 + float64(z*float64(S3+float64(z*S4))) + float64(float64(z*w)*float64(S5+float64(z*S6)))
	v := float64(z * x)
	return x - ((float64(z*float64(float64(0.5*y)-float64(v*r))) - y) - float64(v*S1))
}
