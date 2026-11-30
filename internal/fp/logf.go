package fp

import (
	_ "embed"
	"encoding/binary"
	"math"
	"slices"
)

//go:embed logf_apple_exceptions.bin
var logfExceptionsRaw []byte

var logfExceptionX, logfExceptionR = func() ([]uint32, []uint32) {
	n := len(logfExceptionsRaw) / 8
	xs, rs := make([]uint32, n), make([]uint32, n)
	for i := range n {
		xs[i] = binary.LittleEndian.Uint32(logfExceptionsRaw[8*i:])
		rs[i] = binary.LittleEndian.Uint32(logfExceptionsRaw[8*i+4:])
	}
	return xs, rs
}()

// ! Apple logf is not correctly rounded: on 13,537 inputs (the embedded exception table) it
// ! returns the neighbour of float32(log64(x)). doc/spec/14-fp.md §3.
func Logf(x float32) float32 {
	b := math.Float32bits(x)
	if i, ok := slices.BinarySearch(logfExceptionX, b); ok {
		return math.Float32frombits(logfExceptionR[i])
	}
	return float32(log64(float64(x)))
}

func LogfFTZ(x float32) float32 {
	if b := math.Float32bits(x); b&0x7f800000 == 0 {
		x = math.Float32frombits(b & 0x80000000)
	}
	return Logf(x)
}

// ! Not proven equal to Apple log on all inputs: use only on fixed inputs that a darwin test
// ! compares with Apple log.
func LogFixed(x float64) float64 { return log64(x) }

func log64(x float64) float64 {
	const (
		Ln2Hi = 6.93147180369123816490e-01
		Ln2Lo = 1.90821492927058770002e-10
		L1    = 6.666666666666735130e-01
		L2    = 3.999999999940941908e-01
		L3    = 2.857142874366239149e-01
		L4    = 2.222219843214978396e-01
		L5    = 1.818357216161805012e-01
		L6    = 1.531383769920937332e-01
		L7    = 1.479819860511658591e-01
	)
	switch {
	case x != x || math.IsInf(x, 1):
		return x
	case x < 0:
		return math.NaN()
	case x == 0:
		return math.Inf(-1)
	}
	f1, ki := math.Frexp(x)
	if f1 < math.Sqrt2/2 {
		f1 *= 2
		ki--
	}
	f := f1 - 1
	k := float64(ki)
	s := f / (2 + f)
	s2 := float64(s * s)
	s4 := float64(s2 * s2)
	t1 := float64(s2 * float64(L1+float64(s4*float64(L3+float64(s4*float64(L5+float64(s4*L7)))))))
	t2 := float64(s4 * float64(L2+float64(s4*float64(L4+float64(s4*L6)))))
	R := t1 + t2
	hfsq := float64(float64(0.5*f) * f)
	return float64(k*Ln2Hi) - ((hfsq - (float64(s*(hfsq+R)) + float64(k*Ln2Lo))) - f)
}
