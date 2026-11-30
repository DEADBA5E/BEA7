package beatnet

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

// ! TF runs every kernel with FPCR.FZ=1: subnormal inputs read as zero and a result whose exact
// ! value is below 2^-126 becomes a signed zero. The helpers assume flushed operands.
const flmin = 0x1p-126

func ftz(x float32) float32 {
	if b := math.Float32bits(x); b&0x7f800000 == 0 {
		return math.Float32frombits(b & 0x80000000)
	}
	return x
}

func addz(a, b float32) float32 { return ftz(a + b) }

func subz(a, b float32) float32 { return ftz(a - b) }

func mulz(a, b float32) float32 {
	r := a * b
	if math.Float32bits(r)&0x7fffffff <= 0x00800000 && r != 0 {
		if p := float64(a) * float64(b); math.Abs(p) < flmin {
			return math.Float32frombits(math.Float32bits(r) & 0x80000000)
		}
	}
	return r
}

func divz(a, b float32) float32 {
	r := a / b
	if math.Float32bits(r)&0x7fffffff <= 0x00800000 && r != 0 {
		if math.Abs(float64(a)) < flmin*math.Abs(float64(b)) {
			return math.Float32frombits(math.Float32bits(r) & 0x80000000)
		}
	}
	return r
}

// ! A tiny fused result means the operands cancel, so the float64 FMA of it is exact.
func fmaz(a, b, c float32) float32 {
	r := fp.FMA32(a, b, c)
	if math.Float32bits(r)&0x7fffffff <= 0x00800000 && r != 0 {
		if s := fp.FMA(float64(a), float64(b), float64(c)); math.Abs(s) < flmin {
			return math.Float32frombits(math.Float32bits(r) & 0x80000000)
		}
	}
	return r
}
