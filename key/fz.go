package key

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

const (
	dblMin = 0x1p-1022
	fltMin = 0x1p-126

	fltMinBits = 0x3810000000000000
)

// ! The app runs analyses with FPCR.FZ = 1: a binary32 result whose unrounded magnitude is below 2^-126
// ! becomes a signed zero, and denormal inputs read as zero. The helpers do one binary32 op through binary64
// ! (exact or innocuously double-rounded for + - * / sqrt) and apply the flush.
func c32(d float64) float32 {
	if d < fltMin && d > -fltMin {
		return float32(math.Copysign(0, d))
	}
	return float32(d)
}

func z64(d float64) float64 {
	if d < dblMin && d > -dblMin {
		return math.Copysign(0, d)
	}
	return d
}

// ! A binary32 sum or difference below 2^-126 is exact, so flushing the native result's subnormals is the
// ! same as flushing the unrounded value. A product rounds, so one at or below 2^-126 is redone exactly.
func ftz(r float32) float32 {
	if b := math.Float32bits(r); b&0x7f800000 == 0 {
		return math.Float32frombits(b & 0x80000000)
	}
	return r
}

func add(a, b float32) float32 { return ftz(float32(a + b)) }
func sub(a, b float32) float32 { return ftz(float32(a - b)) }
func mul(a, b float32) float32 {
	r := float32(a * b)
	if math.Float32bits(r)&0x7fffffff <= 0x00800000 && r != 0 {
		return c32(float64(a) * float64(b))
	}
	return r
}
func div(a, b float32) float32 { return c32(float64(a) / float64(b)) }
func sqrt32(a float32) float32 { return c32(math.Sqrt(float64(a))) }

// ! FMADD Sd with FZ: a*b is exact in binary64 and a*b + c rounds once more, so float32(s) is correctly
// ! rounded unless s lies exactly on a binary32 midpoint (low 29 bits 1<<28), which goes to fp.FMA32.
func fma32(a, b, c float32) float32 {
	s := float64(float64(a)*float64(b)) + float64(c)
	if s < fltMin && s > -fltMin {
		return float32(math.Copysign(0, s))
	}
	if math.Float64bits(s)&0x1fffffff != 0x10000000 {
		return float32(s)
	}
	return fp.FMA32(a, b, c)
}

func add64(a, b float64) float64    { return z64(a + b) }
func mul64(a, b float64) float64    { return z64(float64(a * b)) }
func fma64(a, b, c float64) float64 { return z64(fp.FMA(a, b, c)) }
func f32bits(u uint32) float32      { return math.Float32frombits(u) }
func f64bits(u uint64) float64      { return math.Float64frombits(u) }
func trunc32(x float32) int32       { return fp.Fcvtzs32(float64(x)) }
func fmaxnm(a, b float32) float32 {
	if a != a {
		return b
	}
	if b != b {
		return a
	}
	if a >= b {
		if a == b && a == 0 && math.Signbit(float64(a)) {
			return b
		}
		return a
	}
	return b
}

func sqrtF64(x float64) float64 { return math.Sqrt(x) }
