package phrase

import (
	"slices"
	"sort"
)

func ratiosInplace(x []float64, cnt int) ([]float64, []float64) {
	n := len(x)
	raw := make([]float64, n)
	R := make([]float64, n)
	for k := 1; k <= cnt; k++ {
		fix003(x, k-1)
		fix003(x, k)
		r := x[k] / x[k-1]
		raw[k] = r
		if r >= 1.0 {
			R[k] = r
		} else {
			R[k] = 1.0 / r
		}
	}
	return raw, R
}

func normRatio(a []float64) (x, R, raw []float64) {
	x = slices.Clone(a)
	n := len(x)
	s := invMax(firstMax(x))
	if n > 1 {
		for i := 0; i < n-1; i++ {
			x[i] = x[i] * s
		}
	}
	if n > 2 {
		raw, R = ratiosInplace(x, n-2)
	} else {
		raw, R = make([]float64, n), make([]float64, n)
	}
	return x, R, raw
}

func anaData23(A, B, X, C []float64, bp int) [12][]float64 {
	m := len(A) - bp + 1
	nb := m >> 2
	if m < 0 {
		nb = (m + 3) >> 2
	}
	P := make([]float64, max(nb, 0))
	cnt := max(nb-1, 1)
	if m > 7 {
		s := bp - 1
		for k := 0; k < cnt; k++ {
			P[k] = sumRange(A, s, s+3) * 0.25
			s += 4
		}
	}
	sc := 0.0
	if nb > 0 {
		sc = firstMax(P)
	}
	sc = invMax(sc)
	if m > 7 {
		for k := 0; k < cnt; k++ {
			P[k] = P[k] * sc
		}
	}
	var rawP, RP []float64
	if m > 11 {
		rawP, RP = ratiosInplace(P, max(nb, 3)-2)
	} else {
		rawP, RP = make([]float64, len(P)), make([]float64, len(P))
	}
	Bn, RB, rawB := normRatio(B)
	Cn, RC, rawC := normRatio(C)
	Xn, RX, rawX := normRatio(X)
	return [12][]float64{P, RP, rawP, Bn, RB, rawB, Cn, RC, rawC, Xn, RX, rawX}
}

func sortDescIdx(v []float64, base int) []int {
	order := make([]int, len(v))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return v[order[a]] > v[order[b]] })
	for i := range order {
		order[i] += base
	}
	return order
}

func judge23Sub(a, b, c []float64, off int) []int {
	n := len(a)
	if n < 10 {
		return nil
	}
	mean := g003(sumRange(b, 3, n-4) / float64(n-6))
	im := 1
	if n-6 > 0 {
		_, im = maxIdx1(a[3 : n-3])
	}
	I := sortDescIdx(b[3:n-3], 1)
	T := append([]int(nil), I[:4]...)
	sort.Sort(sort.Reverse(sort.IntSlice(T)))
	Tp := append([]int(nil), T...)
	u := 0
	for j := 0; j < 3; j++ {
		x0, x1 := T[j], T[j+1]
		den, num := b[x1+2], b[x0+2]
		var r float64
		if den == 0 {
			r = num * k333
		} else {
			r = num / den
		}
		if x0-x1 == 1 && u+4 < n-6 {
			if j == 0 {
				if !(r >= 1.7 || c[x0+2] > 1.8) {
					Tp[0] = 0
					u = 1
				}
			} else if r < 1.7 && c[x0+2] <= 1.8 {
				Tp[j] = 0
				u++
			}
			if c[x0+2] > 1.8 {
				Tp[j+1] = 0
				u++
			}
		}
	}
	copy(I[:4], Tp)
	out := make([]int, u+4)
	thr := mean * 1.0573000000000001
	cnt := 0
	for k := 0; k < u+4; k++ {
		v := I[k]
		if v == 0 {
			continue
		}
		s19 := sumRange(b, v, v+1)
		s20 := sumRange(b, v-1, v+1)
		f25 := g003(sumRange(a, v-1, v+1) * 0.3333333333333333)
		f21 := g003(sumRange(b, v+3, v+4) * 0.5)
		f22 := g003(sumRange(b, v+4, v+5) * 0.5)
		f23 := g003(a[v+1])
		f24 := b[v+2]
		if !(mean*1.05 < f24 || im == v) {
			continue
		}
		f26 := a[v+2]
		q := f26 / f25
		c1 := !(q <= mean*1.09) || !(q >= 0.9174311926605504/mean)
		if !(c1 || im == v) {
			continue
		}
		c2 := s19*0.5 < thr && s20*0.3333333333333333 < thr
		if !(c2 || (im == v && f26/f23 > 1.1)) {
			continue
		}
		if f21 >= 1.2 {
			le := f24/f21 <= mean && f22 >= 1.2 && f24/f22 <= mean
			if le && (f24 <= 1.4 || (b[v+5]+b[v+3])*0.5 >= 1.2) {
				continue
			}
		}
		out[k] = off - 1 + v + 3
		cnt++
	}
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	if cnt == 0 {
		return []int{0}
	}
	sort.Ints(out)
	for i := 0; i < 3; i++ {
		if out[0] != 0 {
			return out
		}
		out = out[1:]
	}
	if out[0] == 0 {
		return []int{0}
	}
	return out
}

func vhBar(x, bp int) int { return cvt(float64(float64(x-bp)*0.25) + 1.5) }

func containsInt(v []int, x int) bool {
	for _, y := range v {
		if y == x {
			return true
		}
	}
	return false
}

func judge23(arrs [12][]float64, ieOut []int, ie, bp, c int) []int {
	m := min(len(arrs[0]), min(len(arrs[3]), len(arrs[6])))
	var A [9][]float64
	for i := 0; i < 9; i++ {
		A[i] = arrs[i][:m]
	}
	P, RP, rawP, Bn, RB, rawB, Cn, RC, rawC := A[0], A[1], A[2], A[3], A[4], A[5], A[6], A[7], A[8]
	var Q []int
	for _, x := range ieOut {
		v := vhBar(x, bp)
		if v > m {
			v = 0
		}
		Q = append(Q, v)
	}
	sort.Ints(Q)
	Q2 := append([]int(nil), Q...)
	for i := 0; i < len(Q)-1; i++ {
		if Q[i] == Q[i+1] {
			Q2[i] = 0
		}
	}
	Z := append([]int(nil), Q2...)
	sort.Ints(Z)
	u18 := len(Z)
	if Z[0] < 1 {
		broke := false
		for k := 0; k < 4; k++ {
			Z = Z[1:]
			if len(Z) > 0 && Z[0] > 0 {
				u18 = 3 - k
				broke = true
				break
			}
		}
		if !broke {
			u18 = 0
		}
	}
	sz := 0
	for _, v := range Z {
		sz += v
	}
	if u18 == 0 || sz == 0 {
		Z = []int{0}
	}
	iv5 := vhBar(ie, bp)
	if u18 >= 2 && iv5-Z[0] == 1 {
		Z = Z[1:]
	}
	out := append([]int(nil), Z...)
	u18 = out[len(out)-1]
	if u18 < 4 {
		u18 = 3
	}
	u30 := min(u18+19, m)
	u1 := m
	if u18-2 <= u30 {
		u1 = u18 - 2
	}
	L := [3][]int{{0}, {0}, {0}}
	iv21 := m - u18 - 1
	var last []int
	if iv21 > -16 {
		var cnt int
		if iv21 < 0 {
			cnt = (iv21+15)/16 + 1
		} else {
			cnt = iv21/16 + 1
		}
		u29 := u1
		groups := [3][3][]float64{{P, RP, rawP}, {Bn, RB, rawB}, {Cn, RC, rawC}}
		for it := 0; it < cnt; it++ {
			off := u29 - 1
			ln := u30 - u29 + 1
			for gi, g := range groups {
				sl := func(x []float64) []float64 {
					lo := max(off, 0)
					hi := min(off+ln, len(x))
					if hi < lo {
						hi = lo
					}
					return x[lo:hi]
				}
				r := judge23Sub(sl(g[0]), sl(g[1]), sl(g[2]), u29)
				if r != nil {
					last = r
				}
				L[gi] = append(L[gi], last...)
				if c == 1 && gi != 1 {
					L[gi] = []int{0}
				}
			}
			if m-u30 < 10 {
				break
			}
			u30 += 16
			if m <= u30 {
				u30 = m - 1
			}
			u29 += 16
		}
	}
	W := append(append(append([]int(nil), L[0]...), L[1]...), L[2]...)
	sort.Ints(W)
	W2 := append([]int(nil), W...)
	for i := 0; i < len(W)-1; i++ {
		if W[i+1] == W[i] {
			W2[i+1] = 0
		}
	}
	W = sortDelete0(W2)
	out = append(out, W...)
	Y := append([]int(nil), out...)
	for i := 0; i < len(out)-1; i++ {
		if out[i] != 0 && out[i] == out[i+1]-1 {
			Y[i] = 0
		}
	}
	out = sortDelete0(Y)
	if len(out) == 0 || out[0] != 1 {
		out = append([]int{1}, out...)
	}
	n := len(out)
	S := make([]float64, n)
	K := append([]int(nil), out...)
	for i := 0; i < n; i++ {
		u := K[i] - 1
		f31 := float64(RC[u]*0.9) + float64((RB[u]+RP[u])*1.05)
		if out[i] > 2 {
			S[i] = (RB[out[i]-2] + f31) * 0.25
		} else if out[i] == 1 {
			S[i] = 0
		} else {
			S[i] = f31 * 0.3333333333333333
		}
	}
	for i := 1; i < n-1; i++ {
		fix003(S, i)
		fix003(S, i+1)
		a, b := S[i], S[i+1]
		r := b / a
		if !(1.0 <= b/a) {
			r = a / b
		}
		if r >= 1.07 && out[i+1]-out[i] < 4 {
			if b <= a {
				if K[i+1] != 5 && K[i+1] != 9 && K[i+1] != iv5 && b < 1.6 {
					K[i+1] = 0
				}
			} else if K[i] != 5 && K[i] != 9 && K[i] != iv5 && a < 1.6 {
				K[i] = 0
			}
		}
	}
	res := []int{out[0]}
	for i := 1; i < n; i++ {
		if K[i] != 0 {
			res = append(res, out[i])
		}
	}
	for i := range res {
		res[i] = (bp - 4) + res[i]*4
	}
	_ = rawB
	_ = rawC
	return res
}

func shortBreak(F1, F2 []float64, N, nb int) []int {
	a0 := scaleMax(F1)
	a := make([]float64, N)
	copy(a, a0)
	b := make([]float64, N)
	copy(b, F2)
	Ra, Rb := make([]float64, N), make([]float64, N)
	Ma, Mb := make([]float64, N), make([]float64, N)
	var fa, fb float64
	if N < 6 {
		fa, fb = k003, k003
	} else {
		ca, cb := 0, 0
		for i := 1; i < N-4; i++ {
			for q := 0; q < 2; q++ {
				x, R, M := a, Ra, Ma
				if q == 1 {
					x, R, M = b, Rb, Mb
				}
				fix003(x, i)
				fix003(x, i-1)
				r := x[i] / x[i-1]
				R[i], M[i] = r, r
				if R[i] >= 1.0 {
					M[i] = 0
					if q == 0 {
						ca++
					} else {
						cb++
					}
				}
			}
		}
		fa, fb = k003, k003
		if ca != 0 {
			fa = sum8(Ma) / float64(ca)
		}
		if cb != 0 {
			fb = sum8(Mb) / float64(cb)
		}
	}
	_, buf := fsortDelete0Buf(Ra)
	thr := fa * 0.65
	if N > 0 {
		u := N
		for i := 0; i < N; i++ {
			if thr < buf[i] || buf[i] <= 0 {
				u = i
				break
			}
		}
		if u > 13 {
			thr = buf[12]
		}
	}
	C := make([]int, nb)
	k := 0
	if N > 20 {
		for i := 0; i < N-20; i++ {
			if Ra[i+16] < thr && Rb[i+16] < fb*0.95 &&
				((a[i+15] > 0.5 && (b[i+15] > 0.2 || b[i+14] > 0.2)) ||
					(a[i+15] > 0.2 && (b[i+15] > 0.5 || b[i+14] > 0.5))) {
				C[k] = i + 17
				k++
			}
		}
	}
	for j := 0; j < nb; j++ {
		if C[j] != 0 {
			if r := crem4(C[j]); r == 1 || r == 2 {
				C[j] = 0
			}
		}
	}
	for j := 0; j < nb; j++ {
		u := C[j]
		if u != 0 {
			s := k333
			if a[u-1] != 0 {
				s = 1.0 / a[u-1]
			}
			all := true
			for t := 0; t < 4; t++ {
				if !(a[u+t]*s <= 2.5) {
					all = false
					break
				}
			}
			if all {
				C[j] = 0
			}
		}
	}
	C = sortDelete0(C)
	if len(C) == 0 {
		return make([]int, nb)
	}
	o := make([]int, len(C))
	for i, x := range C {
		if x&3 == 0 {
			o[i] = cdiv4(x) + 1
		} else {
			o[i] = cdiv4(x) + 2
		}
	}
	return o
}

func souonChange(F []float64) []int {
	L := len(F)
	nb := cdiv4(L)
	P := make([]float64, max(nb, 0))
	R := make([]float64, max(nb, 0))
	if L >= 8 {
		for k := 0; k < max(nb-1, 1); k++ {
			P[k] = sumRange(F, 4*k, 4*k+3) * 0.25
		}
		if L >= 12 {
			for k := 1; k < max(nb-1, 2); k++ {
				fix003(P, k-1)
				fix003(P, k)
				r := P[k] / P[k-1]
				if r < 1.0 {
					R[k] = 1.0 / r
				} else {
					R[k] = r
				}
			}
		}
	}
	out := make([]int, max(nb, 0))
	if L > 19 {
		c := 0
		for i := 0; i < max(nb, 5)-4; i++ {
			x := R[i+1]
			if x != 0 && !(x < 1.8) {
				if sumRange(R, i+3, i+4)*0.5 <= 1.11 {
					out[c] = i + 2
					c++
				}
			}
		}
	}
	return out
}

func snareFillin(F []float64, nb int) []int {
	out := make([]int, nb)
	S := make([]float64, nb)
	raw := make([]float64, nb)
	Hi := make([]float64, nb)
	Lo := make([]float64, nb)
	if nb > 4 {
		for w := 0; w < nb-4; w++ {
			S[w] = sum8(findpeaksEx(F[32*w : 32*w+32]).pks)
		}
	}
	var lo, hi float64
	if nb < 1 {
		lo, hi = 0.00255, 0.00345
	} else {
		s := invMax(firstMax(S))
		for i := 0; i < nb; i++ {
			v := S[i] * s
			if v == 0 {
				v = k003
			}
			S[i] = v
		}
		if nb < 2 {
			lo, hi = 0.00255, 0.00345
		} else {
			for i := 1; i < nb; i++ {
				if S[i-1] != 0 {
					raw[i] = S[i] / S[i-1]
				}
			}
			ch, cl := 0, 0
			for i := 1; i < nb; i++ {
				x := raw[i]
				if x >= 1.0 {
					Hi[i] = x
					ch++
				} else if x != 0 {
					Lo[i] = x
					cl++
				}
			}
			hi, lo = 0.00345, 0.00255
			if ch != 0 {
				hi = float64(sum8(Hi)*1.15) / float64(ch)
			}
			if cl != 0 {
				lo = float64(sum8(Lo)*0.85) / float64(cl)
			}
		}
	}
	q := nb >> 4
	Hs := slices.Clone(Hi)
	sort.Sort(sort.Reverse(sort.Float64Slice(Hs)))
	if nb > 15 && q <= nb && hi <= Hs[q-1] {
		hi = Hs[q-1]
	}
	L2, _ := fsortDelete0Buf(Hs)
	if nb < 16 || len(L2) < q {
		if nb < 6 {
			return out
		}
	} else if L2[q-1] <= lo {
		lo = L2[q-1]
	}
	k := 0
	det := false
	for u := 1; u < nb-4; u++ {
		if det {
			det = false
			continue
		}
		x, y1, y2 := raw[u], raw[u+1], raw[u+2]
		s0, s1 := S[u-1], S[u]
		if !(x > hi || x < lo) {
			det = false
			continue
		}
		if !(0.85 < y2 && y2 < 1.15) {
			det = false
			continue
		}
		det = false
		if x < 1.0 && y1 > lo {
			ok := s0 > 0.3
			if x <= 0.5 {
				ok = s0 > 0.5
			}
			if ok {
				if y1*x < 0.8 {
					out[k] = u + 1
				} else {
					out[k] = u + 2
				}
				k++
				det = true
			}
		}
		if x > 1.0 && !(y1 >= hi) {
			if x >= 2.0 {
				if s1 <= 0.5 && !det {
					det = false
					continue
				}
			} else if !det && s1 <= 0.4 {
				det = false
				continue
			}
			if y1*x > 0.8 {
				out[k] = u + 1
			} else {
				out[k] = u + 2
			}
			k++
			det = true
		}
	}
	return out
}

func vocalIn(F []float64) []int {
	L := len(F)
	V := scaleMax(F)
	nb := cdiv4(L)
	Bn := make([]int, L)
	P := make([]float64, max(nb, 0))
	R := make([]float64, max(nb, 0))
	if L > 7 {
		for k := 0; k < max(nb-1, 1); k++ {
			P[k] = sumRange(V, 4*k, 4*k+3)
		}
		if L > 11 {
			for k := 1; k < max(nb-1, 2); k++ {
				if P[k-1] != 0 {
					R[k] = P[k] / P[k-1]
				}
			}
		}
	}
	if L > 4 {
		for i := 0; i < L-4; i++ {
			if V[i] > 0 {
				Bn[i] = 1
			}
		}
	}
	var b4 bool
	if L == 4 {
		b4 = true
	} else {
		s := 0
		for _, v := range Bn {
			s += v
		}
		f := float64(s) / float64(L-4)
		b4 = f < 0.8 && f < 0.6
	}
	out := make([]int, L)
	k := 0
	sum3 := func(i int) int {
		s := 0
		for q := i; q < i+3 && q < L; q++ {
			s += Bn[q]
		}
		return s
	}
	if L >= 5 {
		cnt := 0
		b12 := false
		for i := 0; i < L-4; i++ {
			if Bn[i] == 0 {
				if cnt > 6 {
					b12 = true
				}
				cnt++
			} else {
				if b12 && sum3(i) >= 2 {
					out[k] = i + 1
					k++
				}
				b12 = false
				cnt = 0
			}
		}
	}
	if b4 && L > 8 {
		cnt := 0
		b12 := false
		for u := 0; u < L-8; u++ {
			if Bn[u] == 0 {
				if cnt < 7 {
					b12 = cnt > 1 || b12
					cnt++
				} else {
					cnt++
					b12 = false
				}
			} else {
				if b12 {
					if sum3(u) > 2 && V[u] >= 0.7 && (R[u>>2] >= 1.8 || R[(u>>2)+1] >= 3.0) {
						out[k] = u + 1
						k++
					}
				}
				cnt = 0
				b12 = false
			}
		}
	}
	out = sortDelete0(out)
	for i := range out {
		out[i] = cdiv4(out[i]) + 1
	}
	return out
}

func candidatesAdjust(V, C2 []int, bp, nb int) []int {
	A := append([]int(nil), C2...)
	A90 := append([]int(nil), A...)
	for i := 0; i < len(A)-1; i++ {
		if A[i+1] == A[i]+1 {
			A90[i] = 0
		}
	}
	A = sortDelete0(A90)
	Bv := make([]int, len(V))
	for i, x := range V {
		Bv[i] = cdiv4(x-bp) + 1
	}
	if len(Bv) > 1 {
		for j := 1; j < len(Bv); j++ {
			x := Bv[j]
			for i := range A {
				if A[i] == x || A[i] == x-1 || A[i] == x+1 {
					A[i] = 0
				}
			}
		}
	}
	out := sortDelete0(append(Bv, A...))
	for len(out) > 0 && out[len(out)-1] > nb-4 {
		out = out[:len(out)-1]
	}
	for i := range out {
		out[i] = (bp - 4) + 4*out[i]
	}
	return out
}

func addGenre23(F1, F2, F3, F4, F5 []float64, cand []int, bp int) []int {
	v, _ := fsortDelete0Buf(F2)
	N := len(v)
	nb := cdiv4(N)
	a0 := make([]int, nb)
	a0 = append(a0, shortBreak(F1, F2, N, nb)...)
	a0 = append(a0, souonChange(F5)...)
	a0 = append(a0, snareFillin(F3, nb)...)
	allc := append(a0, vocalIn(F4)...)
	s := append([]int(nil), allc...)
	sort.Ints(s)
	for i := range s {
		for j := range s {
			if i != j && s[i] == s[j] {
				s[j] = 0
			}
		}
	}
	C2 := sortDelete0(s)
	return candidatesAdjust(cand, C2, bp, nb)
}
