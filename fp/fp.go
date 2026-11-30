package fp

import "math"

func Fcvtzs32(x float64) int32 {
	switch {
	case x != x:
		return 0
	case x >= 2147483647.0:
		return math.MaxInt32
	case x <= -2147483648.0:
		return math.MinInt32
	}
	return int32(x)
}

func Fcvtzs64(x float64) int64 {
	switch {
	case x != x:
		return 0
	case x >= 9223372036854775807.0:
		return math.MaxInt64
	case x <= -9223372036854775808.0:
		return math.MinInt64
	}
	return int64(x)
}

func Fcvtas32(x float64) int32 { return Fcvtzs32(math.Round(x)) }

func Fcvtas64(x float64) int64 { return Fcvtzs64(math.Round(x)) }

func Fcvtms64(x float64) int64 { return Fcvtzs64(math.Floor(x)) }

func Frintz(x float64) float64 { return math.Trunc(x) }

func Frinta(x float64) float64 { return math.Round(x) }

func Frinta32(x float32) float32 { return float32(math.Round(float64(x))) }

func Frintn(x float64) float64 { return math.RoundToEven(x) }

// ! Ties return the first operand, matching the comparisons rekordbox's reference code makes.
func Fmaxnm(a, b float64) float64 {
	if a != a {
		return b
	}
	if b != b {
		return a
	}
	if a >= b {
		return a
	}
	return b
}

func Fminnm(a, b float64) float64 {
	if a != a {
		return b
	}
	if b != b {
		return a
	}
	if a <= b {
		return a
	}
	return b
}

func Fmaxnm32(a, b float32) float32 { return float32(Fmaxnm(float64(a), float64(b))) }

func Fminnm32(a, b float32) float32 { return float32(Fminnm(float64(a), float64(b))) }

func FMA(a, b, c float64) float64 { return math.FMA(a, b, c) }

func Fmsub(n, m, a float64) float64 { return math.FMA(-n, m, a) }

func Fnmsub(n, m, a float64) float64 { return math.FMA(n, m, -a) }

func FMA32(a, b, c float32) float32 {
	if r, ok := FMA32Try(a, b, c); ok {
		return r
	}
	return fma32Slow(a, b, c)
}

// ! Inlinable fast path of FMA32 for hot loops: when ok is false, call FMA32.
// ! The float64 FMA rounds the exact sum once; rounding that to float32 is correct unless it is
// ! exactly a float32 midpoint (low 29 mantissa bits 1000...0) or outside the float32 normal
// ! range (biased exponent outside [1023-125, 1023+126]). ±0 is exact.
func FMA32Try(a, b, c float32) (r float32, ok bool) {
	s := math.FMA(float64(a), float64(b), float64(c))
	bits := math.Float64bits(s)
	return float32(s), (bits>>52)&0x7ff-(1023-125) < 252 && bits&(1<<29-1) != 1<<28 || bits<<1 == 0
}

func fma32Slow(a, b, c float32) float32 {
	p := float64(float64(a) * float64(b))
	s := float64(p + float64(c))
	bb := float64(s - p)
	e := float64(float64(p-float64(s-bb)) + float64(float64(c)-bb))
	r := float32(s)
	if e == 0 || math.IsInf(s, 0) || s != s {
		return r
	}
	lo, hi := r, r
	if float64(r) < s {
		hi = math.Nextafter32(r, float32(math.Inf(1)))
	} else if float64(r) > s {
		lo = math.Nextafter32(r, float32(math.Inf(-1)))
	} else {
		return r
	}
	mid := halfToOverflow(lo) + halfToOverflow(hi)
	if s != mid {
		return r
	}
	if e > 0 {
		return hi
	}
	return lo
}

// ! Infinity stands for ±2^128 here, the float32 overflow threshold, so the midpoint between
// ! ±MaxFloat32 and overflow is found.
func halfToOverflow(x float32) float64 {
	if math.IsInf(float64(x), 0) {
		return math.Copysign(0x1p127, float64(x))
	}
	return float64(float64(x) / 2)
}

func Fmsub32(n, m, a float32) float32 { return FMA32(-n, m, a) }

func Sxth(v int64) int32 { return int32(int16(v)) }

func Wrap32(v int64) int32 { return int32(v) }
