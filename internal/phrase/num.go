package phrase

import (
	"math"
	"slices"
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const (
	k003 = 0.003
	k333 = 333.3333333333333
)

func dbits(b uint64) float64 { return math.Float64frombits(b) }

func cvt(x float64) int { return int(fp.Fcvtzs32(x)) }

func sdiv(a, b int) int {
	if b == 0 {
		return 0
	}
	return a / b
}

func srem(a, b int) int { return a - sdiv(a, b)*b }

// ! clang's 8-lane vectorised reduction, the order of every MatArray sum and vector loop:
// ! lanes i%8 over n&^7 elements (lane 0 starts at init), (((l0+l2)+l4)+l6) + (((l1+l3)+l5)+l7),
// ! then the tail in order. fused: FMLA accumulation of t*t.
func lane8(t []float64, init float64, fused bool) float64 {
	n := len(t)
	s := init
	m := 0
	if n >= 8 {
		var l [8]float64
		l[0] = init
		m = n &^ 7
		for i := 0; i < m; i += 8 {
			for j := 0; j < 8; j++ {
				if fused {
					l[j] = fp.FMA(t[i+j], t[i+j], l[j])
				} else {
					l[j] = t[i+j] + l[j]
				}
			}
		}
		v0 := l[2] + l[0]
		v1 := l[3] + l[1]
		v0 = l[4] + v0
		v1 = l[5] + v1
		v0 = l[6] + v0
		v1 = l[7] + v1
		s = v0 + v1
	}
	for i := m; i < n; i++ {
		if fused {
			s = fp.FMA(t[i], t[i], s)
		} else {
			s = t[i] + s
		}
	}
	return s
}

func sum8(a []float64) float64 { return lane8(a, 0, false) }

func sqsum8(a []float64) float64 { return lane8(a, 0, true) }

func sumRange(a []float64, i, j int) float64 {
	if j < i {
		return 0
	}
	return sum8(a[i : j+1])
}

// ! lastMax and firstMax differ only on ties of ±0 and on NaN; each mirrors its caller in the binary.
func lastMax(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	m := a[0]
	for _, v := range a[1:] {
		if m <= v {
			m = v
		}
	}
	return m
}

func firstMax(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	m := a[0]
	for _, v := range a[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

func minVal(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	m := a[0]
	for _, v := range a[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func argmax(a []float64) int {
	if len(a) == 0 {
		return -1
	}
	k := 0
	for i, v := range a {
		if v > a[k] {
			k = i
		}
	}
	return k
}

func maxIdx1(a []float64) (float64, int) {
	if len(a) == 0 {
		return 0, -1
	}
	k := 0
	for i, v := range a {
		if v > a[k] {
			k = i
		}
	}
	return a[k], k + 1
}

func sl(a []float64, lo, hi int) []float64 {
	if lo < 0 {
		lo = 0
	}
	if hi > len(a) {
		hi = len(a)
	}
	if hi < lo {
		return nil
	}
	return a[lo:hi]
}

func invMax(mx float64) float64 {
	if mx == 0 {
		return k333
	}
	return 1.0 / mx
}

func scaleMax(a []float64) []float64 {
	s := invMax(firstMax(a))
	o := make([]float64, len(a))
	for i, v := range a {
		o[i] = v * s
	}
	return o
}

func fix003(a []float64, i int) float64 {
	if a[i] == 0 {
		a[i] = k003
	}
	return a[i]
}

func fixZero(a []float64, i int, v float64) float64 {
	if a[i] == 0 {
		a[i] = v
	}
	return a[i]
}

func atLeast1Ratio(r float64) float64 {
	if r < 1.0 {
		return 1.0 / r
	}
	return r
}

func sortDelete0(v []int) []int {
	s := slices.Clone(v)
	slices.Sort(s)
	k := 0
	for k < len(s) && s[k] == 0 {
		k++
	}
	return s[k:]
}

func fsortDelete0Buf(v []float64) ([]float64, []float64) {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	k := 0
	for k < len(s) && s[k] == 0 {
		k++
	}
	vals := s[k:]
	buf := append(append([]float64(nil), vals...), s[len(s)-k:]...)
	return vals, buf
}

func fsortDescDelete0Buf(v []float64) ([]float64, []float64) {
	s := append([]float64(nil), v...)
	sort.Sort(sort.Reverse(sort.Float64Slice(s)))
	k := len(s)
	for k > 0 && s[k-1] == 0 {
		k--
	}
	return s[:k], s
}
