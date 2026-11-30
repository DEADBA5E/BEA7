package phrase

import (
	"math"
	"slices"
	"sort"
)

const (
	k0833 = 0.8333333333333334
	k0869 = 0.8695652173913044
)

func g003(x float64) float64 {
	if x == 0 {
		return k003
	}
	return x
}

func rndBar(x int) int {
	f := 1.0 + float64(float64(x-1)*0.25)
	h := 0.5
	if f < 0 {
		h = -0.5
	}
	return cvt(f + h)
}

func scaleInplace(a []float64) {
	s := 1.0 / firstMax(a)
	if s == 0 {
		s = k003
	}
	for i := 0; i < len(a)-1; i++ {
		a[i] = a[i] * s
	}
}

func ratioTables(X []float64) ([]float64, []float64) {
	raw := make([]float64, 28)
	R := make([]float64, 28)
	for k := 1; k < 28; k++ {
		r := g003(X[k]) / g003(X[k-1])
		raw[k] = r
		R[k] = atLeast1Ratio(r)
	}
	return raw, R
}

func top3(R []float64) []int {
	v := R[:17]
	order := make([]int, 17)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return v[order[a]] > v[order[b]] })
	var keep []int
	for j, i := range order {
		ix := i + 1
		if j < 16 && ix <= 3 && v[ix-1] < 1.35 {
			continue
		}
		keep = append(keep, ix)
	}
	T := append([]int(nil), keep[:min(5, len(keep))]...)
	del := func(i int) { T = append(T[:i], T[i+1:]...) }
	if T[1]-T[0] == 1 {
		del(1)
	} else if T[0]-T[1] == 1 {
		del(0)
	}
	if T[2]-T[1] == 1 {
		del(2)
	} else if T[1]-T[0] == 1 {
		del(1)
	}
	if len(T) > 3 {
		T = T[:3]
	}
	for len(T) < 3 {
		T = append(T, 0)
	}
	sort.Ints(T)
	return T
}

func ieJudge(v int, Xn, raw, R []float64, phaseC bool) bool {
	if v == 2 {
		return raw[1] > 1.0 && (R[3]+R[2])*0.5 < 1.4 && R[1] > 1.5
	}
	if v < 3 {
		return false
	}
	var mean float64
	var st int
	if raw[1] >= 0.85 {
		mean = sumRange(Xn, 0, v-2) / float64(v-1)
		st = 1
	} else {
		mean = sumRange(Xn, 1, v-2) / float64(v-2)
		st = 2
	}
	hi := max(st, v-1)
	seg := make([]float64, 0, hi-(st-1))
	for i := st - 1; i < hi; i++ {
		seg = append(seg, math.Abs(mean-Xn[i]))
	}
	mad := sum8(seg) / float64(v-st)
	if !phaseC {
		mad = g003(mad)
	}
	x := Xn[v-1]
	var to718 bool
	if mad >= 0.005 {
		r1 := x / (mad + mean)
		r2 := x / (mean - mad)
		to718 = r1 <= 1.15 && r2 >= k0869
	} else {
		to718 = !(math.Abs(mean-x)/mad > 15.0)
	}
	const f87c = 2
	flag := 0
	if to718 {
		if v < 4 {
			return false
		}
		if R[v-1] > 1.3 {
			w := 4
			if v < 10 {
				w = 2
			}
			i64 := v - w - 1
			m := 0.0
			if v-2-i64 >= 0 {
				m = sumRange(Xn, i64, v-2) / float64(v-2-i64+1)
			}
			dev := 0.0
			if i64 < v-1 {
				for i := i64; i < i64+w; i++ {
					dev = math.Abs(m-Xn[i]) + dev
				}
			}
			if x/(dev/float64(w)+m) <= 1.2 && k0833 <= x/(m-dev/float64(w)) {
				flag = f87c
			} else {
				flag = 1
			}
		} else {
			flag = f87c
		}
	} else if v > 3 {
		flag = 1
	}
	if flag != f87c {
		if len(Xn) < v+3 {
			if flag == 0 {
				return false
			}
		} else {
			// ! 0x10236b8f0 compares bar v with bar v+2, not v+1.
			p := Xn[v+2]
			if p == 0 {
				Xn[v+2] = k003
				p = k003
			}
			a := (R[v+1] + R[v]) * 0.5
			rr := atLeast1Ratio(Xn[v] / p)
			b := (R[v+2] + R[v+1]) * 0.5
			return a < 1.4 || b < 1.4 || a < R[v-1]*0.6 || b < R[v-1]*0.6 || rr < 1.1
		}
	}
	var s float64
	if phaseC {
		s = sumRange(Xn, v-3, v-2) * 0.5
	} else {
		s = sumRange(Xn, v-4, v-2) * 0.3333333333333333
	}
	q := x / g003(s)
	return !(q <= 1.4 && !(q < 0.7))
}

func ieAdjust(v int, Xn, raw []float64) int {
	p := Xn[v+1]
	if p == 0 {
		Xn[v+1] = k003
		p = k003
	}
	if v < 3 && !(raw[v-1] > 1.6) {
		return v
	}
	r := raw[v]
	if raw[v-1] <= 1.0 {
		if r*raw[v-1] > 0.83 {
			v++
		}
	} else if !(r <= 1.15 && !(r < 0.6)) {
		q := Xn[v-1] / p
		if q > 1.05 || q < 0.95 {
			v++
		}
	}
	return v
}

func ieRise(A []float64, bp int) int {
	L := len(A)
	iv20 := L - (bp - 1)
	nb := iv20 >> 2
	if iv20 < 0 {
		nb = (iv20 + 3) >> 2
	}
	P := make([]float64, max(nb, 0))
	cnt := max(nb-1, 1)
	if iv20 > 7 {
		s := bp - 1
		for k := 0; k < cnt; k++ {
			P[k] = sumRange(A, s, s+3) * 0.25
			s += 4
		}
	}
	sc := 1.0 / firstMax(P)
	if sc == 0 {
		sc = k003
	}
	if iv20 > 7 {
		for k := 0; k < cnt; k++ {
			P[k] = P[k] * sc
		}
	}
	R := make([]float64, 25)
	for k := 1; k < 25; k++ {
		if P[k-1] == 0 {
			P[k-1] = k003
		}
		R[k] = P[k] / P[k-1]
	}
	var cand []int
	for k := 0; k < 25; k++ {
		if R[k] >= 2.0 && P[k] > 0.095 {
			cand = append(cand, k+1)
		}
	}
	var L760 []int
	lastIs := func(c int) bool { return len(L760) > 0 && L760[len(L760)-1] == c }
	for _, c := range cand {
		p := g003(P[c-1])
		a3 := g003(sumRange(P, c, c+2) * 0.3333333333333333)
		a2 := g003(sumRange(P, c, c+1) * 0.5)
		r3, r2 := atLeast1Ratio(a3/p), atLeast1Ratio(a2/p)
		if r3 > 1.3 || r2 > 1.2 {
			continue
		}
		L760 = append(L760, c)
	}
	nc := len(cand)
	if nc > 0 && len(L760) < nc {
		D3 := make([]float64, 3)
		D7 := make([]float64, 7)
		av3 := make([]float64, nc)
		av7 := make([]float64, nc)
		dev := make([]float64, nc)
		rat := make([]float64, nc)
		for u, c := range cand {
			s3 := sumRange(P, c, c+2)
			var m7 float64
			if nb < c+7 {
				if nb-1-c >= 0 {
					m7 = sumRange(P, c, nb-1) / float64(nb-1-c+1)
				}
			} else {
				m7 = float64(sumRange(P, c, c+6) * 0.14285714285714285)
			}
			m3 := float64(s3 * 0.3333333333333333)
			for j := 0; j < 7; j++ {
				if c+1+j < nb {
					D7[j] = math.Abs(P[c+j] - m7)
					if j < 3 {
						D3[j] = math.Abs(P[c+j] - m3)
					}
				}
			}
			av3[u] = sum8(D3) / 3
			av7[u] = sum8(D7) / 7
			if av3[u] <= 0.1 && av7[u] <= 0.13 && !lastIs(c) {
				L760 = append(L760, c)
			}
		}
		if len(L760) < nc {
			w := 0
			for u, c := range cand {
				if c >= 5 {
					w = 4
				} else if c >= 2 {
					w = c - 1
				}
				Q := slices.Clone(P[c-1-w : c-1])
				m := 0.0
				if w >= 1 {
					m = sum8(Q) / float64(w)
				}
				m = g003(m)
				for i := range Q {
					Q[i] = math.Abs(Q[i] - m)
				}
				if w >= 1 {
					dev[u] = sum8(Q) / float64(w)
				}
				rat[u] = P[c-1] / m
				if av3[u] <= 0.14 && av7[u] <= 0.16 && dev[u] <= 0.04 && rat[u] >= 3.0 && !lastIs(c) {
					L760 = append(L760, c)
				}
			}
			if len(L760) < nc {
				for u, c := range cand {
					if av3[u] <= 0.18 && av7[u] <= 0.3 && dev[u] <= 0.01 && rat[u] >= 3.0 && !lastIs(c) {
						L760 = append(L760, c)
					}
				}
			}
		}
	}
	if nc == 0 || len(L760) == 0 {
		return 0
	}
	Ls := append([]int(nil), L760...)
	sort.Ints(Ls)
	r := Ls[0]
	if len(Ls) > 1 && Ls[1]-r == 1 {
		r = Ls[1]
	}
	return r
}

func ieVocal(U []float64) (int, int, []int) {
	mx := firstMax(U)
	sc := k333
	if mx != 0 {
		sc = 1.0 / mx
	}
	V := make([]float64, 112)
	for i := range V {
		V[i] = U[i] * sc
	}
	posc := func(a, b int) int {
		c := 0
		for i := a; i < b; i++ {
			if V[i] > 0 {
				c++
			}
		}
		return c
	}
	var S []int
	for i := 0; i < 96; i++ {
		s := 1.0
		if (i & 3) != 0 {
			s = (V[i+2] + V[i+1]) + V[i+3]
		}
		if V[i] >= 0.5 && s != 0 {
			cnt := posc(i, i+8)
			if cnt < 4 {
				continue
			}
			m := sumRange(V, i, i+7) / float64(cnt)
			if (cnt == 4 && m < 0.5) || (cnt >= 5 && m < 0.4) {
				continue
			}
			S = append(S, i+1)
		}
	}
	beat, found := 0, false
	for t := 0; t < 92; t++ {
		pre := sumRange(V, 0, t+4)
		if t+5 > 34 && pre != 0 {
			break
		}
		if !(V[t+5] > 0) {
			continue
		}
		cnt := posc(t+5, t+21)
		m := sumRange(V, t+5, t+20) * 0.0625
		if !((cnt > 7 && m > 0.1) || (cnt > 5 && m > 0.2)) {
			continue
		}
		mp := sumRange(V, 4, t+4) / float64(t+1)
		p3 := (V[t+7] * V[t+5]) * V[t+8]
		p2 := V[t+6] * V[t+5]
		if (p3 > 0 || p2 > 0) && !(mp >= 0.05) {
			beat, found = t+6, true
			break
		}
	}
	if !found {
		hit := false
		for u := 8; u < 34; u++ {
			sp := sumRange(V, 0, u-1)
			var Q [8]float64
			for k := 0; k < min(u>>2, 8); k++ {
				B := make([]float64, 4)
				for q := 0; q < 4; q++ {
					if 4*k+q < u && V[4*k+q] > 0 {
						B[q] = 1
					}
				}
				Q[k] = sum8(B)
			}
			stop := false
			for k := 0; k < 7; k++ {
				if Q[k] >= 3.0 && Q[k+1] >= 3.0 {
					stop = true
					break
				}
			}
			if stop {
				break
			}
			if V[u] > 0 && posc(u, u+4) > 2 {
				s12 := sumRange(V, u, u+11)
				pc4, pc8 := posc(u+4, u+8), posc(u+8, u+12)
				if pc4 > 2 && pc8 > 2 && s12*0.08333333333333333 > 0.4 {
					if !(sp/float64(u) >= s12*0.041666666666666664) {
						beat, hit = u+1, true
						break
					}
				}
			}
		}
		if !hit {
			for t2 := 14; t2 < 73; t2++ {
				pre := sumRange(V, 0, t2-8)
				if !(V[t2-7] > 0) {
					continue
				}
				cnt := posc(t2-7, t2+1)
				s24 := sumRange(V, t2-7, t2+16)
				s8 := sumRange(V, t2-7, t2)
				pre = pre / float64(t2-7)
				if cnt > 2 && s24*0.041666666666666664 >= 0.1 && !(pre >= 0.04) {
					if s8/float64(cnt) >= 0.65 || (V[t2-7] > 0.7 && V[t2-6] > 0.3 && V[t2-5] > 0.3) {
						beat = t2 - 6
						break
					}
				}
			}
		}
	}
	S0, S1 := 0, 0
	if len(S) > 0 {
		S0 = S[0]
	}
	if len(S) > 1 {
		S1 = S[1]
	}
	a, b := rndBar(beat), rndBar(S0)
	u := beat
	if b == 1 || (b == 4 && a == 5) || (b == 8 && a == 9) || !(a == 8 && b == 9) {
		f18 := true
		if !(b == 1 || (b == 4 && a == 5) || (b == 8 && a == 9)) {
			f18 = a < b && a != 1
		}
		if !((b != 5 || a != 4) && f18) {
			u, a = S0, b
		}
		if !(a > 1) {
			return a, u, S
		}
	} else {
		a, u = 9, S0
	}
	x := a
	if 14 <= u && u <= 19 {
		x = 5
	}
	a = x
	if 30 <= u && u <= 35 {
		a = 9
	}
	if !((14 <= u && u <= 19) || (30 <= u && u <= 35)) {
		if a == 8 {
			if rndBar(S1) == 9 {
				a = 9
			}
		} else if a == 4 {
			if rndBar(S1) == 5 {
				a = 5
			}
		}
	}
	return a, u, S
}

func reorderC(T []int, R []float64) []int {
	a, b, c := T[0], T[1], T[2]
	if R[a-1] == 0 {
		R[a-1] = k003
	}
	fb := R[b-1]
	if fb == 0 {
		R[b-1] = k003
		fb = k003
	}
	f18 := true
	if a > 2 && b-a == 2 {
		f18 = !(2.0 < fb/R[a-1] || (R[b]+R[b-2]+R[b+1]) < (R[a]+R[a-2]+R[a+1]))
	}
	f15 := true
	if c-b == 2 {
		if R[c-1]/fb <= 2.0 {
			f15 = (R[b] + R[b-2] + R[b+1]) <= (R[c] + R[c-2] + R[c+1])
			if !(f18 || f15) {
				return []int{c, b, a}
			}
		} else {
			if f18 {
				return []int{a, c, b}
			}
			return []int{c, b, a}
		}
	}
	if !f18 {
		return []int{b, a, c}
	}
	if !f15 {
		return []int{a, c, b}
	}
	return []int{a, b, c}
}

type ieRes struct {
	end, flag int
	out       []int
}

func introEndJudge(A, B, C []float64, bp int, U []float64) ieRes {
	r0 := ieRise(A, bp)
	r1, _, _ := ieVocal(U)
	scaleInplace(B)
	rawB, RB := ratioTables(B)
	Bn := slices.Clone(B[:27])
	RBm := slices.Clone(RB)
	for k := 1; k < 17; k++ {
		if Bn[k-1] < 0.02 && Bn[k] < 0.02 && RB[k] < 3.0 {
			RBm[k] = 1.0
		}
	}
	r2 := 0
	for _, v := range top3(RBm) {
		if ieJudge(v, Bn, rawB, RBm, false) {
			r2 = ieAdjust(v, Bn, rawB)
			break
		}
	}
	scaleInplace(C)
	rawC, RC := ratioTables(C)
	Cn := slices.Clone(C[:27])
	RCm := slices.Clone(RC)
	T := reorderC(top3(RCm), RCm)
	r3 := 0
	for _, v := range T {
		if ieJudge(v, Cn, rawC, RCm, true) {
			r3 = ieAdjust(v, Cn, rawC)
			break
		}
	}
	out := [4]int{r0, r1, r2, r3}
	var O [4]int
	for i, x := range out {
		if x != 1 {
			O[i] = x
		}
	}
	var E [3][4]int
	var sE [3]int
	for j := 0; j < 3; j++ {
		for i := 0; i < 4; i++ {
			if O[j] == O[i] {
				E[j][i] = 1
				sE[j]++
			}
		}
	}
	s0, s1, s2 := sE[0], sE[1], sE[2]
	var F [4]float64
	allthree := !((s0 < 3 || O[0] == 0) && (s1 < 3 || O[1] == 0))
	maj := 0
	if allthree {
		if s0 >= 3 && O[0] != 0 {
			maj = O[0]
		} else {
			maj = O[1]
		}
		F = [4]float64{3, 3, 3, 3}
	} else {
		if s0 == 2 && O[0] != 0 {
			for i := 0; i < 4; i++ {
				F[i] = float64(E[0][i])
			}
		}
		if s1 == 2 && O[1] != 0 && O[0] != O[1] {
			for i := 0; i < 4; i++ {
				F[i] += float64(E[1][i])
			}
		}
		if s2 == 2 && O[2] != 0 && O[0] != O[2] && O[1] != O[2] {
			for i := 0; i < 4; i++ {
				F[i] += float64(E[2][i])
			}
		}
		set := map[int]bool{}
		for _, v := range O {
			set[v] = true
		}
		var Uq []int
		for v := range set {
			Uq = append(Uq, v)
		}
		sort.Ints(Uq)
		if len(Uq) > 0 && Uq[0] == 0 {
			Uq = Uq[1:]
		}
		if len(Uq) == 1 {
			for i := 0; i < 4; i++ {
				if O[i] == Uq[0] && Uq[0] != 0 {
					F[i] += 0.4
				}
			}
		} else if len(Uq) > 1 {
			for i := 0; i < 4; i++ {
				for j := range Uq {
					if O[i] == Uq[j] && Uq[j] != 0 {
						switch j {
						case 0:
							if Uq[1]-Uq[0] > 3 {
								F[i] = F[i] + 0.7
							} else {
								F[i] = F[i] + 0.4
							}
						case 1:
							if Uq[1]-Uq[0] < 4 {
								F[i] = F[i] + 0.2
							}
						default:
							F[i] = F[i] + -0.35
						}
					}
				}
			}
		}
		order := []int{0, 1, 2, 3}
		sort.SliceStable(order, func(a, b int) bool { return O[order[a]] > O[order[b]] })
		for j := 0; j < 3; j++ {
			I0, I1 := order[j]+1, order[j+1]+1
			if O[order[j]]-O[order[j+1]] == 1 {
				F[I0-1] += 0.75
				if I1 == 1 {
					F[0] += 0.86
				} else if I0 == 3 && I1 == 4 {
					F[2] += 0.3
				}
			}
		}
		for i := 0; i < 4; i++ {
			if O[i] == 0 {
				F[i] = 0
			} else {
				var add float64
				switch O[i] {
				case 2:
					add = 1.2
				case 3:
					add = 1.3
				case 5, 17:
					add = 1.8
				case 9:
					add = 1.85
				default:
					if O[i] > 17 {
						add = 0.44999999999999996
					} else {
						add = 1.0
					}
				}
				F[i] = F[i] + add
			}
		}
	}
	Dd := make([]float64, len(B))
	for i := 1; i < len(B); i++ {
		Dd[i] = math.Abs(B[i] - B[i-1])
	}
	k := O[2] - 1
	if O[2] > 0 && RB[k] < 1.3 && Dd[k] < 0.09 {
		F[2] = 0
		O[2] = 0
	}
	if !allthree {
		set := map[float64]bool{}
		for _, v := range F {
			set[v] = true
		}
		var F2 []float64
		for v := range set {
			F2 = append(F2, v)
		}
		sort.Sort(sort.Reverse(sort.Float64Slice(F2)))
		order := []int{0, 1, 2, 3}
		sort.SliceStable(order, func(a, b int) bool { return F[order[a]] > F[order[b]] })
		i0 := order[0]
		r := O[i0]
		maj = r
		neq := 0
		for j := 0; j < 4; j++ {
			if F[j] == F[order[j]] {
				neq++
			}
		}
		if len(F2) > 1 && neq == 1 && F2[1] == F[2] {
			d := r - O[2]
			if d < 0 {
				d = -d
			}
			if d < 5 && F[i0]-F[2] <= 1.1 && i0+1 != 1 {
				var x float64
				if r2 >= 1 {
					x = rawB[r2-1]
				} else {
					x = rawC[27]
				}
				if 0.32 <= x && x <= 1.5 {
					maj = r
				} else {
					maj = O[2]
				}
			}
		}
	}
	end := bp
	outb := make([]int, 4)
	for i, o := range O {
		if o != 0 {
			outb[i] = (bp - 4) + o*4
		}
	}
	if maj != 0 {
		end = bp - 4 + maj*4
	}
	return ieRes{end: end, flag: 1, out: outb}
}

func cdiv4(x int) int {
	if x < 0 {
		return (x + 3) >> 2
	}
	return x >> 2
}

func crem4(x int) int {
	if x > 0 {
		return x & 3
	}
	return -((-x) & 3)
}

func tile(x []float64, k int) []float64 {
	o := make([]float64, 0, len(x)*k)
	for i := 0; i < k; i++ {
		o = append(o, x...)
	}
	return o
}

func introEndJudgeMain(A, B, C []float64, bp int, U []float64, SP []int) ([]int, int, int) {
	nb := min(min(cdiv4(len(A)), len(B)), min(len(C), cdiv4(len(U))))
	res, flag := 0, 0
	var out []int
	short := false
	if nb < 2 {
		out = []int{0}
		short = true
	} else {
		a := slices.Clone(A[:4*nb])
		b := slices.Clone(B[:nb])
		c := slices.Clone(C[:nb])
		u := slices.Clone(U[:4*nb])
		if nb < 28 {
			k := ((nb+27)&0xFF)/(nb&0xFF) + 2
			a, b, c, u = tile(a, k), tile(b, k), tile(c, k), tile(u, k)
		}
		r := introEndJudge(a, b, c, bp, u)
		out = append([]int(nil), r.out...)
		res, flag = r.end, r.flag
		short = nb < 8
		if short {
			out, res, flag = []int{0}, 0, 0
		}
	}
	if short {
		flag = 0
	}
	P := append([]int(nil), out...)
	sumP := func() int {
		s := 0
		for _, v := range P {
			s += v
		}
		return s
	}
	if !short && sumP() == 0 {
		if nb < 28 {
			flag = 0
		} else {
			flag, out, res = 1, []int{bp}, bp
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	if !short && sumP() != 0 && nb < 28 {
		flag = 1
		for i := range P {
			if P[i] <= nb {
				res = P[i]
			} else {
				P[i] = 0
			}
		}
		if sumP() == 0 {
			out, res = []int{bp}, bp
		}
	}
	Q := make([]int, len(out))
	for i, o := range out {
		Q[i] = cdiv4(o - bp)
		if o-bp > 3 {
			Q[i]++
		}
	}
	if len(SP) > 0 && SP[0] != 0 {
		found := false
		for k := len(SP); k >= 1; k-- {
			for _, o := range out {
				if SP[k-1] == o {
					res, flag, found = SP[k-1], 1, true
				}
			}
		}
		if !found {
			m := crem4(cdiv4(SP[0]-bp) + 1)
			best := 0
			for i := 0; i < len(out)-1; i++ {
				if crem4(Q[i]) == m {
					if best == 0 {
						best = out[i]
					} else {
						best = min(best, out[i])
					}
				}
			}
			if best != 0 {
				res, flag = best, 1
			}
		}
	}
	return out, res, flag
}
