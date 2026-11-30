package fp

import "math"

func f64(b uint64) float64 { return math.Float64frombits(b) }

const defaultNaN = 0x7ff8000000000000

// ! Log10 and Exp10 transcribe Apple libsystem_m log10 and __exp10 (arm64, macOS 26), FMA where
// ! Apple uses FMADD/FMSUB/FNMSUB; neither is correctly rounded.
func Log10(x float64) float64 {
	u := math.Float64bits(x)
	if u-1<<52 >= 0x7fe0000000000000 {
		switch {
		case x != x:
			return x
		case x == 0:
			return math.Inf(-1)
		case x < 0:
			return f64(defaultNaN)
		case int64(u-1<<52) >= 0:
			return x
		}
		// ! Positive subnormal: (bits | 1.0) - 1.0 normalises, then the exponent drops by 1022.
		v := float64(f64(u|0x3ff0000000000000) - 1.0)
		u = math.Float64bits(v) + 0xc020000000000000
	}
	e := int64(u+log10K[0]) >> 52
	m := u & (1<<52 - 1)
	idx := (m + 1<<44) >> 45
	f := f64(m | 0x3ff0000000000000)
	c, t := f64(log10Tab[idx][0]), f64(log10Tab[idx][1])
	r := Fnmsub(f, c, 1.0)
	p16 := FMA(r, f64(log10Poly[1]), f64(log10Poly[0]))
	p19 := r + f64(log10Poly[3])
	p21 := r + f64(log10Poly[5])
	r2 := float64(r * r)
	p18 := FMA(r, p19, f64(log10Poly[2]))
	p20 := FMA(r, p21, f64(log10Poly[4]))
	q := float64(float64(float64(r2*p16)*p18) * p20)
	if e != 0 {
		hi := f64(math.Float64bits(t) & log10K[5])
		lo := t - hi
		lo = lo + q
		ef := float64(e)
		hi = FMA(ef, f64(log10K[3]), hi)
		a := float64(ef * f64(log10K[4]))
		b := float64(r * f64(log10K[1]))
		return ((a + b) + lo) + hi
	}
	cf := float64(c * f)
	d6 := cf - 1.0
	ce := Fnmsub(c, f, cf)
	d0 := float64(r * f64(log10K[8]))
	rhi := f64(math.Float64bits(r) & log10K[5])
	d2 := d6 - rhi
	d1 := float64(rhi * f64(log10K[7]))
	d2 = ce + d2
	d5 := t + d1
	d3 := d5 - t
	d0 = FMA(d2, f64(log10K[7]), d0)
	d3 = d1 - d3
	d0 = d0 + d3
	d0 = d0 + q
	return d0 + d5
}

func Exp10(x float64) float64 {
	u := math.Float64bits(x)
	if u >= exp10K[1] && int64(u) >= int64(exp10K[0]) {
		if !(x < 0) {
			return x * f64(exp10K[3])
		}
		// ! Underflow to +0, also for -inf; NaNs of either sign take the branch above.
		return 0
	}
	c3, c4 := f64(exp10Poly[0]), f64(exp10Poly[1])
	d1 := float64(x * c3)
	n := Fcvtms64(d1)
	fr := d1 - float64(n)
	e1 := Fmsub(x, c3, d1)
	corr := Fnmsub(x, c4, e1)
	T, Tl := f64(exp10Tab[n&127][0]), f64(exp10Tab[n&127][1])
	p16 := fr + f64(exp10Poly[2])
	tl := Tl + corr
	p17 := fr + f64(exp10Poly[3])
	f2 := fr + tl
	p18 := FMA(f2, p16, f64(exp10Poly[4]))
	p19 := FMA(f2, p17, f64(exp10Poly[5]))
	q := float64(float64(float64(f2*f64(exp10Poly[6]))*p18) * p19)
	k := n >> 7
	if k+0x3fe >= 0 {
		d0 := FMA(q, T, T)
		return f64(math.Float64bits(d0) + uint64(k)<<52)
	}
	s := f64(math.Float64bits(T) + uint64(k+0x3fe)<<52)
	d3 := s + 1.0
	d4 := d3 - 1.0
	d4 = s - d4
	d4 = FMA(s, q, d4)
	d0 := d3 + d4
	d0 = d0 - 1.0
	return float64(d0 * f64(exp10K[2]))
}
