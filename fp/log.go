package fp

import "math"

// ! Log transcribes Apple libsystem_m log (arm64, macOS 26), FMA where Apple uses FMADD/FNMSUB.
func Log(x float64) float64 {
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
		v := float64(f64(u|0x3ff0000000000000) - 1.0)
		u = math.Float64bits(v) + 0xc020000000000000
	}
	e := int64(u+logK[0]) >> 52
	m := u & (1<<52 - 1)
	idx := (m + 1<<44) >> 45
	f := f64(m | 0x3ff0000000000000)
	c, t, tl := f64(logTab[idx][0]), f64(logTab[idx][1]), f64(logTab[idx][2])
	r := Fnmsub(f, c, 1.0)
	p16 := FMA(r, f64(logPoly[1]), f64(logPoly[0]))
	p19 := r + f64(logPoly[3])
	p21 := r + f64(logPoly[5])
	r2 := float64(r * r)
	p18 := FMA(r, p19, f64(logPoly[2]))
	p20 := FMA(r, p21, f64(logPoly[4]))
	q := float64(float64(float64(r2*p16)*p18) * p20)
	if e != 0 {
		ef := float64(e)
		lo := FMA(ef, f64(logK[3]), tl)
		hi := FMA(ef, f64(logK[2]), t)
		return hi + (r + (lo + q))
	}
	cf := float64(c * f)
	d6 := cf - 1.0
	ce := Fnmsub(c, f, cf)
	rhi := f64(math.Float64bits(d6) & logK[1])
	d2 := ce + (d6 - rhi)
	return (rhi + t) + ((d2 + tl) + q)
}
