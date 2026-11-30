package resample

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

// ! Correctly rounded sin and integer pow in double-double arithmetic: the filter design calls
// ! Apple libm sin() and pow(), whose results are the correctly rounded ones for every argument
// ! this design uses (the coefficient tables match the app's, doc/spec/13-aac.md §6.2).

type dd struct{ hi, lo float64 }

func twoSum(a, b float64) dd {
	s := a + b
	bb := s - a
	return dd{s, (a - (s - bb)) + (b - bb)}
}

func quickTwoSum(a, b float64) dd {
	s := a + b
	return dd{s, b - (s - a)}
}

func twoProd(a, b float64) dd {
	p := float64(a * b)
	return dd{p, fp.FMA(a, b, -p)}
}

func ddAdd(a, b dd) dd {
	s := twoSum(a.hi, b.hi)
	t := twoSum(a.lo, b.lo)
	s.lo += t.hi
	s = quickTwoSum(s.hi, s.lo)
	s.lo += t.lo
	return quickTwoSum(s.hi, s.lo)
}

func ddMul(a, b dd) dd {
	p := twoProd(a.hi, b.hi)
	p.lo += float64(a.hi*b.lo) + float64(a.lo*b.hi)
	return quickTwoSum(p.hi, p.lo)
}

func ddMulF(a dd, b float64) dd {
	p := twoProd(a.hi, b)
	p.lo += float64(a.lo * b)
	return quickTwoSum(p.hi, p.lo)
}

func ddDivF(a dd, b float64) dd {
	q1 := a.hi / b
	p := twoProd(q1, b)
	s := twoSum(a.hi, -p.hi)
	s.lo -= p.lo
	s.lo += a.lo
	q2 := (s.hi + s.lo) / b
	return quickTwoSum(q1, q2)
}

func powInt(x float64, e int) float64 {
	if e == 0 {
		return 1
	}
	r := dd{x, 0}
	for i := 1; i < e; i++ {
		r = ddMulF(r, x)
	}
	return r.hi + r.lo
}

// ! pi/2 to 159 bits.
var pio2 = [3]float64{
	math.Float64frombits(0x3ff921fb54442d18),
	math.Float64frombits(0x3c91a62633145c07),
	math.Float64frombits(0xb91f1976b7ed8fbc),
}

var invFact [40]dd

func init() {
	invFact[0] = dd{1, 0}
	for k := 1; k < len(invFact); k++ {
		invFact[k] = ddDivF(invFact[k-1], float64(k))
	}
}

// ! Correctly rounded for |x| < 2^20.
func sinCR(x float64) float64 {
	if x == 0 {
		return x
	}
	n := math.Round(x / pio2[0])
	r := twoSum(x, -float64(n*pio2[0]))
	r.lo += fp.FMA(-n, pio2[0], float64(n*pio2[0])) // ! exact product remainder
	r = quickTwoSum(r.hi, r.lo)
	r = ddAdd(r, ddMulF(dd{-pio2[1], -pio2[2]}, n))
	var s dd
	q := int(n) & 3
	r2 := ddMul(r, r)
	if q&1 == 0 {
		term := r
		s = r
		for k := 3; k < len(invFact); k += 2 {
			term = ddMul(term, r2)
			t := ddMul(term, invFact[k])
			if (k/2)&1 == 1 {
				t = dd{-t.hi, -t.lo}
			}
			s = ddAdd(s, t)
		}
	} else {
		term := dd{1, 0}
		s = term
		for k := 2; k < len(invFact); k += 2 {
			term = ddMul(term, r2)
			t := ddMul(term, invFact[k])
			if (k/2)&1 == 1 {
				t = dd{-t.hi, -t.lo}
			}
			s = ddAdd(s, t)
		}
	}
	if q >= 2 {
		s = dd{-s.hi, -s.lo}
	}
	return s.hi + s.lo
}
