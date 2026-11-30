package phrase

import (
	"math"
	"slices"
)

var fcaK3 = math.Float64frombits(0x3FE9999999999999)

func fillinCut(cand []int, idx int, lowpeak, X []float64) (int, int) {
	o5, o6 := 0, 0
	c := cand[idx]
	if c-cand[idx-1] < 16 {
		return o5, o6
	}
	q0 := sumRange(lowpeak, c-17, c-14) * 0.25
	q1 := sumRange(lowpeak, c-13, c-10) * 0.25
	q2 := sumRange(lowpeak, c-9, c-6) * 0.25
	q3 := sumRange(lowpeak, c-5, c-2) * 0.25
	switch {
	case q1 < q0*0.5:
		o6, o5 = c-1, c-12
	case q2 < q1*0.5:
		o6, o5 = c-1, c-8
	case q3 < q2*0.5:
		o6, o5 = c-1, c-4
	}
	if o5 != 0 {
		return o5, o6
	}
	Y := slices.Clone(X)
	b := c - 4
	for j := b - 9; j < b-2; j++ {
		fix003(Y, j)
		r := Y[j+1] / Y[j]
		if !(0.7 <= r && r <= 1.5) {
			return o5, o6
		}
	}
	for k := 0; k < 4; k++ {
		p := b - 2 + k
		q := p + 1
		nx := q + 1
		cur, prv := Y[q], Y[p]
		if cur < prv*0.66 {
			s := sumRange(Y, c-9+k, p) * 0.165
			if cur < s && Y[nx]*cur < float64(cur*fcaK3)*prv {
				return nx, c - 1
			}
		}
		if cur > prv+prv {
			s2 := sumRange(Y, c-9+k, p) * 0.5
			if cur > s2 && Y[nx]*cur > cur*(prv+prv) {
				return nx, c - 1
			}
		}
	}
	return o5, o6
}

func fillinSnare(cand []int, idx int, X []float64) (int, int) {
	c := cand[idx]
	if c-cand[idx-1] < 16 {
		return 0, 0
	}
	b := c - 16
	var q [4]float64
	for k := 0; k < 4; k++ {
		q[k] = sum8(X[b-1+4*k:b+3+4*k]) / 4
	}
	var k int
	if q[0]*0.5 <= q[1] {
		if q[1]*0.5 <= q[2] || q[3] <= q[2]*1.25 {
			return 0, 0
		}
		k = 12
	} else if q[2] <= q[1]*1.25 {
		if q[3] <= q[2]*1.25 {
			return 0, 0
		}
		k = 12
	} else {
		k = 8
	}
	return b + k, c - 1
}

func fillinSnareEx(cand []int, hp32 []float64, n8, idx int) (int, int) {
	o6, o7 := 0, 0
	nb := sdiv(n8, 4)
	flags := make([]int, max(nb, 0))
	if n8 >= 20 {
		m := nb - 4
		for u := 0; u < max(m, 1); u++ {
			po := findpeaksEx(hp32[32*u+16 : 32*u+32])
			cnt := len(po.pks)
			v := 0
			if cnt >= 3 {
				var P [8]int
				var Vb [8]float64
				var I [8]int
				j := 0
				for k := 0; k < cnt-1; k++ {
					dd := po.locs[k+1] - po.locs[k]
					ok := false
					if 2 <= dd && dd <= 4 {
						r := po.pks[k+1] / po.pks[k]
						ok = 0.7 < r && r < 1.43
					}
					if ok {
						if j >= 8 {
							panic("phrase: FillinSnareAnaEX run longer than 8")
						}
						P[j], Vb[j], I[j] = dd, po.pks[k], k+1
						j++
					} else {
						j = 0
					}
				}
				if j >= 2 {
					mx := po.pks[I[j-1]]
					for _, x := range Vb {
						if x > mx {
							mx = x
						}
					}
					if 0.1 <= mx {
						v = j
					}
					if v != 0 && mx < 0.35 {
						for k := 0; k < v-1; k++ {
							if P[k] != P[k+1] {
								v = 0
								break
							}
						}
					}
				}
			}
			flags[u] = v
		}
	}
	dd := cand[idx] - cand[0]
	q := sdiv(dd, 4)
	if nb > 3 && dd > 7 && flags[q-1] > 1 && flags[q-2] < 2 {
		o6 = cand[idx] - 2
	}
	return o6, o7
}

func introFeature(cand, codes []int, lowpeak, lp4, X3 []float64, Z []int, hp32 []float64, n8 int) {
	n := len(codes)
	if n < 2 {
		return
	}
	m := n - 1
	for u := 0; u < m; u++ {
		if codes[u] != 10 {
			continue
		}
		a, _ := fillinCut(cand, 1, lowpeak, X3)
		if a == 0 {
			a, _ = fillinSnareEx(cand, hp32, n8, u+1)
			if a == 0 {
				continue
			}
		}
		codes[0] = 110
		Z[0] = a
	}
	for u := 0; u < m; u++ {
		if codes[u] == 10 || codes[u] == 110 {
			if beat4(cand, u+1, lowpeak, lp4) == 1 {
				codes[u]++
			}
		}
	}
}

func upsimpleloopB(cand, codes, before []int, outF []float64) {
	n := len(cand)
	if n < 2 {
		return
	}
	R := make([]int, n)
	i6, u8 := 0, n
	for u := 0; u < n-1; u++ {
		if codes[u] == 31 {
			for w := u; w < n-1; w++ {
				if codes[w+1] != 31 {
					u8 = w + 2
					break
				}
			}
			if i6 == 0 {
				i6 = u8 - (u + 1)
				R[u] = i6
			}
			i6--
		}
	}
	for u := 0; u < n-1; u++ {
		L := R[u]
		if L > 1 {
			_, t := maxIdx1(outF[u : u+L])
			t += u
			for k := u; k < u+L; k++ {
				if k+1 != t {
					codes[k] = before[k]
				}
			}
		}
	}
}

func upFeature(cand, codes []int, lowpeak, X3 []float64, Z []int, hp32 []float64, n8 int) {
	n := len(codes)
	for i := 0; i < n-2; i++ {
		e := i + 1
		if !(30 <= codes[e] && codes[e] <= 33) {
			continue
		}
		idx := i + 2
		a, _ := fillinSnare(cand, idx, lowpeak)
		if a == 0 {
			a, _ = fillinCut(cand, idx, lowpeak, X3)
			if a == 0 {
				a, _ = fillinSnareEx(cand, hp32, n8, idx)
				if a == 0 {
					continue
				}
			}
		}
		codes[e] += 300
		Z[e] = a
	}
}

func hookFeature(cand, codes []int, lowpeak, lp4, X3 []float64, Z []int, hp32 []float64, n8 int) {
	n := len(codes)
	for e := 1; e < n-1; e++ {
		if codes[e] != 40 {
			continue
		}
		a, _ := fillinCut(cand, e+1, lowpeak, X3)
		if a == 0 {
			a, _ = fillinSnareEx(cand, hp32, n8, e+1)
			if a == 0 {
				continue
			}
		}
		codes[e] = 440
		Z[e] = a
	}
	if n >= 3 {
		for e := 1; e < n-1; e++ {
			if codes[e] == 40 || codes[e] == 440 {
				if beat4(cand, e+1, lowpeak, lp4) == 1 {
					codes[e]++
				}
			}
		}
	}
}

func fillAdjust(cand, codes, Z []int, lowpeak, a []float64, fill []int) {
	nl := len(lowpeak)
	S := make([]float64, nl)
	vec := 0
	if nl >= 2 {
		vec = nl &^ 1
	}
	for i := 0; i < nl; i++ {
		a0, a1, a2, a3 := a[4*i], a[4*i+1], a[4*i+2], a[4*i+3]
		// ! clang reassociated the LD4 vector path; an odd last element takes the scalar order.
		if i < vec {
			S[i] = (0.0 + a2) + ((a0 + a1) + a3)
		} else {
			S[i] = (((0.0 + a0) + a1) + a2) + a3
		}
	}
	s1, s2 := invMax(firstMax(lowpeak)), invMax(firstMax(S))
	A := make([]float64, nl)
	B := make([]float64, nl)
	for i := range A {
		A[i] = lowpeak[i] * s1
		B[i] = S[i] * s2
	}
	n := len(cand)
	F := make([]int, n)
	if n > 1 {
		for i := 0; i < n-1; i++ {
			z := Z[i]
			if z == 0 {
				continue
			}
			e := cand[i+1]
			if !(e-z > 2) {
				continue
			}
			cnt := 0
			for _, k := range [4]int{3, 2, 4, 5} {
				if A[e-k] < 0.15 {
					cnt++
				}
			}
			if cnt > 2 && B[e-3] < 0.04 && B[e-4] < 0.04 && (B[e-2] < 0.04 || B[e-5] < 0.04) {
				F[i] = 1
				if z > 8 {
					pc := 0
					for k := 2; k < 10; k++ {
						if 0.4 < A[z-k] {
							pc++
						}
					}
					if pc > 5 {
						F[i] = 2
						fill[i] = 1
					}
				}
			}
		}
		any := false
		for k := 0; k < n-1; k++ {
			if F[k] == 1 || F[k] == 2 {
				any = true
			}
		}
		if any {
			for i := 0; i < n-1; i++ {
				if F[i] == 1 {
					Z[i] = 0
					c := codes[i]
					switch {
					case c >= 401:
						c -= 400
					case c >= 301:
						c -= 300
					case c >= 101:
						c -= 100
					}
					codes[i] = c
				}
			}
		}
	}
}
