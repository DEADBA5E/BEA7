package phrase

import (
	"math"
	"slices"
)

func norm003(a []float64) []float64 {
	v := scaleMax(a)
	for i := range v {
		if v[i] == 0 {
			v[i] = k003
		}
	}
	return v
}

func songStructureJudge(cand []int, A, B []float64) ([]int, int) {
	N := len(cand)
	flag := 1
	if N == 2 {
		return []int{10, 60}, flag
	}
	if N == 1 {
		return []int{10}, flag
	}
	L := len(A)
	out := make([]int, N)
	An := norm003(A)
	Bn := norm003(B)
	R := make([]float64, L)
	for i := 1; i < L; i++ {
		fix003(A, i-1)
		fix003(A, i)
		R[i] = A[i] / A[i-1]
	}
	Q := []float64{An[1]}
	if N >= 4 {
		k := 0
		up := An[1] < An[2]
		meanA := 0.0
		if L >= 1 {
			meanA = sum8(An) / float64(L)
		}
		for {
			take := true
			if cand[k+3]-cand[k+2] < 16 {
				take = meanA*0.65 < An[k+2]
			}
			if take {
				v := An[k+2]
				if up {
					if An[k+3] < v {
						up = false
						Q = append(Q, v)
					} else {
						up = true
					}
				} else if v < An[k+3] {
					up = true
					Q = append(Q, v)
				} else {
					up = false
				}
			}
			k++
			if !(k+2 < N-1) {
				break
			}
		}
	}
	if len(Q) > 3 {
		c := 0
		for i := 1; i < len(Q); i++ {
			if 0.3 <= math.Abs(Q[i-1]-Q[i]) {
				c++
			}
		}
		if c > 2 {
			flag = 0
		}
	}
	out[0] = 10
	out[L-1] = 60
	G := make([]float64, L)
	for i := 1; i < L; i++ {
		fix003(B, i-1)
		G[i] = B[i] / B[i-1]
	}
	mA := 0.0
	if len(A) >= 1 {
		mA = sum8(A) / float64(len(A))
	}
	sA := invMax(mA)
	H := make([]float64, L)
	if L > 2 {
		h := func(i int, fixPrev bool) float64 {
			v := A[i]
			if v != 0 && 0.84 <= Bn[i] {
				if fixPrev {
					fix003(A, i-1)
				}
				fix003(A, i+1)
				return ((v/A[i+1] + v/A[i-1]) * v) * sA
			}
			return 1.0
		}
		H[1] = h(1, true)
		if L-1 != 2 {
			H[2] = h(2, true)
			for i := 3; i < L-1; i++ {
				H[i] = h(i, false)
			}
		}
	}
	var sumH float64
	if L >= 2 {
		sumH = lane8(H[1:L-1], 0, false)
	}
	mH := sumH / float64(L-2)
	sH := invMax(mH)
	Hn := make([]float64, L)
	if L > 2 {
		for i := 1; i < L-1; i++ {
			Hn[i] = H[i] * sH
		}
		for i := 1; i < L-1; i++ {
			if out[i-1] == 40 {
				if 0.7 < Bn[i] && 0.7 < R[i] && R[i] < 1.9 {
					out[i] = 40
				}
			} else {
				v := G[i]
				if (4.0 < v && 0.8 < Bn[i] && 0.3 < A[i]) || (2.0 < v && 0.5 < Bn[i] && 0.75 < A[i]) ||
					(1.2 < v && 0.65 < Bn[i] && 0.45 < A[i]) {
					out[i] = 40
				}
				if out[i] == 0 {
					if v <= 1.5 {
						if 0.8 < Bn[i] && 1.25 < Hn[i] {
							out[i] = 40
						}
					} else if 0.8 < Bn[i] && 1.0 < Hn[i] {
						out[i] = 40
					}
				}
			}
		}
	}
	E1 := make([]float64, L-1)
	E2 := make([]float64, L-1)
	for i := 0; i < L-1; i++ {
		if out[i] == 40 {
			E1[i], E2[i] = B[i], A[i]
		}
	}
	s1, s2 := invMax(firstMax(E1)), invMax(firstMax(E2))
	for i := 0; i < L-1; i++ {
		if out[i] == 40 {
			E1[i] *= s1
			E2[i] *= s2
		}
	}
	for i := 0; i < L-1; i++ {
		if out[i] == 40 && ((E1[i] < 0.48 && H[i] < 1.1) || (E2[i] < 0.48 && H[i] < 1.1)) {
			out[i] = 0
		}
	}
	for i := 0; i < L-1; i++ {
		if out[i] == 40 && out[i+1] == 40 && 1.4 < R[i+1] {
			out[i] = 0
		}
	}
	has40 := false
	if L >= 3 {
		if out[1] == 40 {
			has40 = true
		} else {
			k := 2
			for k != L-1 && out[k] != 40 {
				k++
			}
			has40 = k < L-1
		}
	}
	if !has40 {
		Gc := make([]float64, L-1)
		for i := 1; i < L-1; i++ {
			Gc[i] = G[i]
		}
		_, Gs := fsortDescDelete0Buf(Gc)
		if L > 2 {
			j, c := 0, 0
			for i := 1; i < L-1; i++ {
				if G[i] == Gs[j] {
					if 0.84 < Bn[i] {
						out[i] = 40
						if c > 2 {
							break
						}
						c++
					}
					j++
				}
			}
		}
	}
	if L > 2 {
		for i := 1; i < L-1; i++ {
			if out[i] == 0 && out[i+1] == 40 {
				out[i] = 30
			}
		}
		for i := 1; i < L-1; i++ {
			if out[i] == 0 && out[i-1] == 40 {
				out[i] = 50
			}
		}
		for i := 1; i < L-1; i++ {
			if out[i] == 0 && out[i-1] == 10 && An[i] < 0.5 && R[i] < 1.1 {
				out[i] = 10
			}
		}
		for i := 1; i < L-1; i++ {
			if out[i] == 0 && ((1.0 < R[i] && out[i+1] != 60) ||
				(cand[i+1]-cand[i] < 32 && out[i-1] == 30 && out[i+1] == 30)) {
				out[i] = 30
			}
		}
		for i := 1; i < L-1; i++ {
			if out[i] == 0 && (out[i+1] == 60 || R[i] < 1.0) {
				out[i] = 50
			}
		}
	}
	if out[L-2] == 0 {
		out[L-2] = 50
		if L > 3 {
			k := L - 1
			for q := 0; q < L-3; q++ {
				if out[k] != 30 {
					break
				}
				out[k] = 50
				k--
			}
		}
	}
	if L > 2 {
		cnt40 := 0
		for i := 1; i < L-1; i++ {
			if out[i] == 40 {
				cnt40++
			}
		}
		for i := 1; i < L-1; i++ {
			nxt := out[i+1]
			cur := out[i]
			f540 := out[i-1]
			if out[i-1] == 10 {
				f540 = 30
			} else if nxt == 60 || nxt == 50 {
				f540 = 50
			}
			go584 := cur == 50
			if cur == 0 {
				switch {
				case Bn[i] <= 0.75:
					out[i] = f540
				case 0.7 < An[i] && cnt40 < 4:
					out[i] = 40
				case An[i] <= 0.7 || cnt40 < 4:
					out[i] = f540
				case nxt == 60 || nxt == 50:
					out[i] = 50
					go584 = true
				default:
					out[i] = 30
				}
			}
			if go584 && out[i-1] == 30 && 0.75 < Bn[i] {
				switch {
				case 0.7 < An[i] && cnt40 < 4:
					out[i] = 40
				case An[i] <= 0.7 || cnt40 < 4:
				default:
					if nxt == 60 || nxt == 50 {
						out[i] = 50
					} else {
						out[i] = 30
					}
				}
			}
		}
	}
	for i := 0; i < L-1; i++ {
		if out[i] == 50 && out[i+1] != 60 && 0.9 < Bn[i] && 0.9 < G[i] {
			out[i] = 30
		}
	}
	return out, flag
}

func outroKickout(cand, codes []int, rp2 []uint8) []int {
	out := make([]int, len(cand))
	for i := range cand {
		if codes[i] != 60 {
			continue
		}
		b := cand[i]
		q := sdiv(len(rp2), 4) - b
		m := q + 1
		r := m
		if q >= 0 {
			fl := make([]int, m)
			for t := 0; t < m; t++ {
				s := 4*b - 4 + 4*t
				if int(rp2[s])+int(rp2[s+1])+int(rp2[s+2])+int(rp2[s+3]) != 0 {
					fl[t] = 1
				}
			}
			for u := m; u >= 1; u-- {
				if fl[u-1] == 1 {
					r = u
					break
				}
			}
		}
		pos := r + b
		if r <= q-12 || r == m {
			pos = 0
		}
		out[i] = pos
	}
	return out
}

func beat4(c []int, idx int, L, lp4 []float64) int {
	flag := 0
	a, b := c[idx-1], c[idx]
	w := (b - 2) - (a - 1)
	mean := 0.0
	if w >= 0 {
		mean = sumRange(L, a-1, b-2) / float64(w+1)
	}
	d := 4*b - 4*a
	u1 := d - 1
	if 48 < u1 && len(c)-1 != idx {
		u1 = d - 33
	}
	u12 := sdiv(u1, 4)
	if u1 <= 3 {
		return flag
	}
	P := make([]int, max(u12, 2))
	Q := make([]float64, max(u12, 0))
	S := make([]float64, max(u12, 2))
	if u1 > 7 {
		for t := 0; t < max(u12, 2)-1; t++ {
			s0 := 4*a + 4*t
			v, mi := maxIdx1(lp4[s0 : s0+4])
			vv := v
			if v == 0 {
				vv = k003
			}
			prev := P[t]
			dd := mi - prev
			if dd < 0 {
				dd = -dd
			}
			P[t+1] = mi
			S[t+1] = v
			if mi == prev {
				Q[t] = 1.0
			} else if (dd & 0x7FFFFFFD) == 1 {
				Q[t] = lp4[4*a-1+4*t+prev] / vv
			}
		}
	}
	if len(Q) < 1 || sum8(Q)/float64(len(Q)) <= 0.8 {
		u12b := u12 - 4
		nT := 0
		if u1 > 15 {
			nT = u12b
		}
		T := make([]float64, max(nT, 3))
		if u1 > 27 {
			k2 := max(u12b, 3)
			for s := 2; s < k2; s++ {
				x := fix003(S, s)
				y := fix003(S, s-1)
				if x < y {
					T[s] = y / x
				} else {
					T[s] = x / y
				}
			}
		}
		if nT > 2 {
			m := sumRange(T[:nT], 2, nT-1) / float64(nT-2)
			if !(1.12 <= m) {
				flag = 1
			}
		}
	} else {
		flag = 1
	}
	if mean < 0.22 {
		flag = 0
	}
	return flag
}

func outroFeature(cand, codes []int, lowpeak []float64, rp2 []uint8, lp4 []float64, bp int) ([]int, []int) {
	c := append([]int(nil), cand...)
	k := append([]int(nil), codes...)
	L := slices.Clone(lowpeak)
	Z := make([]int, len(c))
	O2 := outroKickout(c, k, rp2)
	i6 := len(k) - 1
	pos := O2[i6]
	if pos != 0 {
		a := fix003(L, pos-1)
		b := fix003(L, pos-2)
		if 0.8 < a/b || sumRange(L, pos-5, pos-2)*0.25 < 0.05 {
			pos = 0
		}
	}
	last := c[len(c)-1]
	s0 := last + 9
	nL := len(L)
	E := nL
	for j := 0; ; {
		if nL+j < s0 {
			E = nL
			break
		}
		idx := nL - 1 + j
		j--
		if !(L[idx] <= 0.0007) {
			E = nL + j + 2
			break
		}
	}
	cnt := 0
	if s0 <= E {
		cnt = E - s0
	}
	D1 := make([]float64, cnt)
	D2 := make([]float64, cnt)
	ltn := nL - last - 8
	Lt := make([]float64, 0, max(ltn, 0))
	for i := s0 - 1; i < s0-1+ltn && i < nL; i++ {
		Lt = append(Lt, L[i])
	}
	if cnt > 1 {
		x := fix003(Lt, 1)
		y := fix003(Lt, 0)
		D1[1] = x / y
		for u := 2; u < cnt; u++ {
			x = fix003(Lt, u)
			y = fix003(Lt, u-1)
			D1[u] = x / y
			D2[u] = D1[u] / D1[u-1]
		}
		for u := 1; u < cnt; u++ {
			if !(D1[u] < 0.5) {
				continue
			}
			var T []float64
			for t := u + 1; t < cnt; t++ {
				if 0.001 < Lt[t] {
					T = append(T, D1[t])
				}
			}
			if len(T) >= 1 && sum8(T)/float64(len(T)) > 0.86 {
				continue
			}
			skip := false
			for t := u + 1; t < cnt; t++ {
				if 1.1 < D1[t] && 0.001 < Lt[t] {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			p := u + s0
			if pos == 0 || p < pos {
				pos = p
				if p < E-3 {
					rem := srem((1-bp)+p, 4)
					if rem == 2 {
						if u > 1 && (1.3 < D1[u-1] || 1.3 < D1[u-2]) {
							pos = p - 2
						}
					} else if rem == 3 && u > 1 {
						if u-3 < 0 {
							panic("phrase: OutroFeatureAna D1[-1] read")
						}
						if 1.3 < D1[u-2] && 1.3 < D1[u-3] {
							pos = p - 3
						}
					}
				}
			}
		}
		done := false
		for u := 1; u < cnt && !done; u++ {
			if 0.2 < Lt[u] && 2.0 < D1[u] {
				t := u + 1
				for {
					if t >= cnt || Lt[t] < 0.0007 {
						q := s0 + u
						if pos != 0 && pos <= q {
							q = pos
						}
						pos = q
						done = true
						break
					}
					t++
					if !(D1[t-1] <= 1.0) {
						break
					}
				}
			}
		}
	}
	if cnt > 3 {
		for v := 1; v < cnt-2; v++ {
			if 1.3 < D2[v] && D2[v+1] < 1.03 && D2[v+2] < 1.03 {
				if cnt <= v+4 {
					break
				}
				all := true
				for t := v + 3; t < cnt; t++ {
					if !(D2[t] <= 0.91) {
						all = false
						break
					}
				}
				if all {
					q := s0 + v
					if pos != 0 && pos <= q {
						q = pos
					}
					pos = q
					break
				}
			}
		}
	}
	f := E
	if pos != 0 {
		f = pos
	}
	if ((f-bp+1)&3) == 0 && f < E {
		f++
	}
	Z[i6] = f
	c2 := append(c, f)
	if beat4(c2, len(k), L, lp4) == 1 {
		k[i6]++
	}
	return k, Z
}

func in40(v int) bool { return v == 40 || v == 41 || v == 440 || v == 441 }

var remapFLA = map[int]int{110: 10, 111: 11, 330: 30, 331: 31, 332: 32, 333: 33, 440: 40, 441: 41}

func featureLastAdjust(cand, c, Z, outro []int, genre int, B []float64) {
	n := len(c)
	P := append(append([]int(nil), cand...), outro[len(outro)-1])
	if n < 2 {
		if genre != 1 {
			return
		}
	} else {
		if P[2]-P[1] < 9 {
			v := c[1]
			nv := v
			if in40(v) {
				prevok := !in40(c[0])
				if n-1 == 1 {
					if prevok {
						if (v &^ 1) == 40 {
							nv = 60
						} else {
							nv = 61
						}
					}
				} else if !in40(c[2]) && prevok {
					t := map[int]int{40: 10, 41: 11, 440: 110, 441: 111}[v]
					c0 := c[0]
					nv = t
					if c0 == 50 {
						nv = c0
					}
					if (330 <= c0 && c0 <= 333) || (30 <= c0 && c0 <= 33) {
						if v == 40 {
							nv = 30
						} else {
							nv = 330
						}
					}
				}
			}
			c[1] = nv
		}
		if n != 2 {
			for u := 2; u < n; u++ {
				last := u == n-1
				if P[u+1]-P[u] < 9 {
					v := c[u]
					nv := v
					if in40(v) {
						pv := c[u-1]
						cnt := 0
						if !in40(pv) {
							cnt = 1
						}
						if !last && !in40(c[u+1]) {
							cnt++
						}
						if last && cnt == 1 {
							if (v &^ 1) == 40 {
								nv = 60
							} else {
								nv = 61
							}
						} else if !last && cnt == 2 {
							nv = v
							if pv == 50 {
								nv = pv
							}
							if (330 <= pv && pv <= 333) || (30 <= pv && pv <= 33) {
								if v == 40 {
									nv = 30
								} else {
									nv = 330
								}
							}
						}
					}
					c[u] = nv
				}
			}
		}
		if genre != 1 {
			return
		}
		for u := 1; u < n; u++ {
			v := c[u]
			nv := v
			if P[u+1]-P[u] < 32 && (v == 440 || v == 40) {
				if c[u-1] == 441 || c[u-1] == 41 {
					if v == 40 {
						nv = 41
					} else {
						nv = 441
					}
				}
				if u != n-1 && (c[u+1] == 441 || c[u+1] == 41) {
					if v == 40 {
						nv = 41
					} else {
						nv = 441
					}
				}
			}
			c[u] = nv
		}
		for u := 0; u < n-1; u++ {
			d1 := P[u+1] - P[u]
			b8 := d1 < 5
			nxt := c[u+1]
			var remap bool
			if P[u+2]-P[u+1] < 5 {
				if in40(nxt) && 4 < d1 {
					if u <= n-3 {
						b8 = !in40(c[u+2])
					} else {
						b8 = true
					}
					remap = nxt == 50 || nxt == 60 || b8
				} else {
					remap = true
				}
			} else {
				remap = nxt == 50 || nxt == 60 || b8
			}
			if remap {
				Z[u] = 0
				if r, ok := remapFLA[c[u]]; ok {
					c[u] = r
				}
			}
		}
		if n > 3 {
			for u := 2; u < n-1; u++ {
				if P[u+1]-P[u] < 13 {
					v := c[u]
					prev31 := c[u-1] == 331 || c[u-1] == 31
					if v == 330 && prev31 {
						c[u] = 331
					} else if v == 30 && prev31 {
						c[u] = 31
					}
				}
			}
		}
		if n > 2 {
			for u := 1; u < n-1; u++ {
				if P[u+1]-P[u] > 68 {
					if c[u] == 31 {
						c[u] = 30
					} else if c[u] == 331 {
						c[u] = 330
					}
				}
			}
		}
	}
	m := n
	if m > 2 {
		if 31 <= c[m-2] && c[m-2] <= 33 {
			c[m-2] = 30
		}
		if m > 4 {
			any40 := false
			for u := 1; u < m-1; u++ {
				if in40(c[u]) {
					any40 = true
					break
				}
			}
			if !any40 {
				for u := 2; u < m-2; u++ {
					p := c[u-1]
					if ((331 <= p && p <= 333) || (31 <= p && p <= 32)) && c[u+1] == 50 {
						if c[m-1] == 61 {
							c[u] = 41
						} else {
							c[u] = 40
						}
					}
				}
			}
			for u := 1; u < m-1; u++ {
				v := c[u]
				if (v &^ 1) == 332 {
					if 0.28 <= B[u] {
						v = 330
					}
				} else if (v&^1) == 32 && 0.28 <= B[u] {
					v = 30
				}
				c[u] = v
			}
		}
	}
	if n > 1 {
		for u := 0; u < n-1; u++ {
			if Z[u] != 0 && 4 < P[u+1]-Z[u] {
				Z[u] = P[u+1] - 4
			}
		}
	}
}
