package phrase

import (
	"math"
	"slices"
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

var lpSteps = [6]int{32, 64, 16, 96, 48, 80}

func trunc16(r int) int { return sdiv(r, 16) * 16 }

func rep4u8(f []uint8, m int) []uint8 {
	o := make([]uint8, 4*m)
	for i := 0; i < m; i++ {
		for q := 0; q < 4; q++ {
			o[4*i+q] = f[i]
		}
	}
	return o
}

func rep4f(a []float64, m int) []float64 {
	o := make([]float64, 4*m)
	for i := 0; i < m; i++ {
		for q := 0; q < 4; q++ {
			o[4*i+q] = a[i]
		}
	}
	return o
}

func judgeLowpeak(ie int, lp2 []float64, bp int, flag []uint8) (int, []int) {
	E := rep4u8(flag, len(flag))
	F := slices.Clone(lp2[bp-1:])
	ne := len(E)
	if len(F) < ne {
		F = append(F, make([]float64, ne-len(F))...)
	} else {
		F = F[:ne]
	}
	NF := len(F)
	sz := cvt(fp.FMA(float64(NF), 0.0625, 0.5))
	out := make([]int, sz)
	out[0] = ie
	cur, k, step := ie, 2, 1
	for {
		var u int
		if step >= 1 && step <= 6 {
			u = lpSteps[step-1] + cur
		} else {
			u = step*16 + cur
		}
		if u >= NF {
			step++
		} else {
			i1 := u - bp
			if F[i1] == 1.0 || F[i1-1] == 1.0 || E[i1] == 1 {
				if k-1 >= sz {
					panic("phrase: VerseHookJudge_LowPeak heap overflow")
				}
				out[k-1] = u
				k++
				step = 1
				cur = u
			} else {
				step++
			}
		}
		if !(u < NF-4 || step < 7) {
			break
		}
	}
	for j := k - 2; j >= 0; j-- {
		if out[j] == 0 {
			out = append(out[:j], out[j+1:]...)
			k--
		}
	}
	return k - 1, out
}

func breakFind(n int, L []int, bp int, A, B, C []float64) (int, int, int) {
	m := min(len(A), min(len(B), len(C)))
	A4, B4, C4 := rep4f(A, m), rep4f(B, m), rep4f(C, m)
	o1, o2, o3 := 0, 0, 0
	flag := false
	for k := 1; k < n-1; k++ {
		v := L[k]
		i := v - bp
		fix003(A4, i-1)
		fix003(B4, i-1)
		fix003(C4, i-1)
		ra, rb, rc := A4[i]/A4[i-1], B4[i]/B4[i-1], C4[i]/C4[i-1]
		if !(ra < 0.35 && rb < 0.65 && rc < 0.8) {
			continue
		}
		if rb < 0.3 {
			flag = true
			o3 = 1
		}
		add := -1
		var f float64
		for _, lj := range [3][2]int{{4, i + 3}, {8, i + 7}, {12, i + 11}} {
			j := lj[1]
			fix003(A4, j)
			fix003(B4, j)
			fix003(C4, j)
			if A4[j+1]/A4[j] <= 2.7 {
				continue
			}
			f = B4[j+1] / B4[j]
			if f <= 1.3 {
				continue
			}
			if C4[j+1]/C4[j] <= 1.2 {
				continue
			}
			add = lj[0]
			break
		}
		if add < 0 {
			continue
		}
		if flag && f < 2.5 {
			o3 = 0
		}
		o1, o2 = v, v+add
		break
	}
	return o1, o2, o3
}

func bigChangeFind(n int, L []int, bp int, A, B, C, X, lowpeak []float64) [4]int {
	Xc := slices.Clone(X)
	LP := slices.Clone(lowpeak[bp-1:])
	m := min(min(len(A), len(B)), min(len(C), min(cvt(fp.FMA(float64(len(LP)), 0.25, 0.5)), cvt(fp.FMA(float64(len(Xc)), 0.25, 0.5)))))
	A4, B4, C4 := rep4f(A, m), rep4f(B, m), rep4f(C, m)
	var o [4]int
	v0 := L[0]
	b1 := bp - 1
	m2 := m - cvt(fp.FMA(float64(v0-b1), 0.25, 0.5))
	if m2-8 <= 0 {
		return o
	}
	t, found, i23, jExit := 0, false, 0, 0
	for u := 1; ; {
		i23 = t
		s := 4 * u
		j := s + (v0 - b1)
		fix003(A4, j-2)
		fix003(B4, j-2)
		fix003(C4, j-2)
		lp0 := fix003(LP, j-2)
		a, b, c := A4[j-1]/A4[j-2], B4[j-1]/B4[j-2], C4[j-1]/C4[j-2]
		lp1 := LP[j-1]
		x1 := fixZero(Xc, j-1, 0.018)
		x2 := fixZero(Xc, j-2, 0.018)
		hit := true
		if a <= 20.0 || b <= 1.4 || c <= 1.3 {
			l, x := lp1/lp0, x1/x2
			hit = (1.2 < l && 2.5 < a && 2.5 < b && 1.7 < c && 3.0 < x) ||
				(6.5 < l && 8.5 < a && b < 0.95 && 1.0 < x) ||
				(2.7 < b && 2.5 < c && 1.5 < x) ||
				(l < 0.1 && a < 0.1 && 1.0 < b && c < 0.8 && x < 0.8) ||
				(4.0 < l && 2.5 < a && 1.3 < b && c < 1.0 && x < 1.0)
		}
		exit := false
		if hit {
			skip := false
			if n > 1 {
				f := float64(float64(s) * 0.0625)
				if f == math.Trunc(f+0.5) && !found {
					skip = true
				} else if found {
					jExit, exit = j, true
				} else {
					for kk := 1; kk < n; kk++ {
						if L[kk] == s+v0 {
							found = false
							skip = true
							break
						}
					}
				}
			}
			if !exit && !skip {
				if found {
					jExit, exit = j, true
				} else {
					found = true
					t = j
				}
			}
		}
		if exit {
			break
		}
		i23 = t
		u++
		if u == m2-7 {
			jExit = 0
			break
		}
	}
	if i23 != 0 {
		o[0] = trunc16(i23+b1-v0) + v0
		o[1] = i23 + b1
	}
	if jExit != 0 {
		e := jExit + b1
		o[2] = trunc16(e-v0) + v0
		o[3] = e
	}
	return o
}

func irregularJudge(ie int, lp2 []float64, bp, a, b, c, d, e, f, g int, llflag []uint8, h int) (int, []int) {
	LP := func(v int) int { n, _ := judgeLowpeak(v, lp2, bp, llflag); return n }
	E := rep4u8(llflag, len(llflag))
	s8c := 0
	u5 := a
	if b != 0 {
		n1, n2 := LP(b), LP(c)
		thr := n2
		if h == 1 {
			thr = n2 + 2
		}
		if n1 <= thr {
			u5 = c
		} else {
			u5 = a
		}
	}
	u11 := u5
	u12 := u11
	if d != 0 && u11 != e {
		n1, n2 := LP(d), LP(e)
		if n1 <= n2 {
			u12 = e
			if u11 != a {
				s8c = e
				u12 = u11
			}
		}
	}
	a4 := s8c
	if u12 != g && f != 0 && s8c == 0 {
		n1, n2 := LP(f), LP(g)
		switch {
		case n2 < n1:
			a4 = 0
		case u12 == a:
			a4, u12 = 0, g
		default:
			s8c, a4 = g, g
		}
	}
	var out []int
	n784 := 0
	if !(a == 0 || u12 != a) {
		i2 := 1 - bp
		cond := func(x int) bool {
			return 0 < i2+x && (0.0 < lp2[x-1] || 0.0 < lp2[x-2] || E[i2+x-1] != 0)
		}
		start, ac := 0, 0
		switch {
		case a > 1:
			if (i2+a < 1) || (lp2[a-1] <= 0 && lp2[a-2] <= 0 && E[i2+a-1] == 0) {
				ac = 0
			} else {
				ac = max(LP(a), 0)
			}
			start = 4
		case a > -3:
			start = 4
		case a > -7:
			start = 8
		case a > -11:
			start = 12
		}
		if start == 0 {
			out, n784 = []int{ie}, 0
		} else {
			arg7 := a
			if start <= 4 {
				x := a + 4
				if cond(x) {
					cnt := LP(x)
					if cnt <= ac {
						arg7 = a
					} else {
						arg7 = x
					}
					ac = max(ac, cnt)
				}
			}
			if start <= 8 {
				x := a + 8
				if cond(x) {
					cnt := LP(x)
					if cnt > ac {
						arg7 = x
					}
					ac = max(ac, cnt)
				}
			}
			x := a + 12
			u12 = arg7
			if cond(x) {
				cnt := LP(x)
				if cnt > ac {
					u12 = x
				}
			}
		}
	}
	if out == nil {
		if u12 == a {
			out, n784 = []int{ie}, 0
		} else {
			n784, out, a4 = 1, []int{ie, u12}, s8c
		}
	}
	if a4 != 0 {
		n784 = 2
		out = append(out, s8c)
	}
	return n784, out
}

func ratioCalcVerse(k int, A, B, C, D, E, F []float64, scale float64) float64 {
	fix003(A, k-1)
	fix003(A, k-2)
	q := cvt(fp.FMA(float64(k), 0.25, 0.5))
	fix003(A, k-3)
	fix003(B, q-1)
	fix003(B, q)
	fix003(C, q-1)
	fix003(C, q)
	fix003(D, k-1)
	fix003(D, k-2)
	e1 := fix003(E, q-1)
	e2 := fix003(E, q)
	var r, f float64
	if F[k-1] == 0 && F[k-2] != 0 {
		r, f = A[k-2]/A[k-3], F[k-2]
	} else {
		r, f = A[k-1]/A[k-2], F[k-1]
	}
	if f == 0.8 || f == 0.4 {
		r = r * 0.7
	}
	RA := atLeast1Ratio(r)
	s := (F[k-4] + F[k-5]) + (F[k-3] + F[k-2])
	if s == 3.0 {
		RA = RA * 1.2
	}
	RB := atLeast1Ratio(B[q] / B[q-1])
	RC := atLeast1Ratio(C[q] / C[q-1])
	RD := atLeast1Ratio(D[k-1] / D[k-2])
	RE := atLeast1Ratio(e2 / e1)
	return (((RB + RA) + (RC + RD)) + RE) * scale
}

var vaSteps = [8]int{32, 64, 16, 96, 48, 80, 128, 112}

func judgeAll(n784 int, L []int, bp int, lp2 []float64, llf, mlf, hhf []uint8, lowpeak, llb, mlb, iel, alb []float64) []int {
	A, B, C, Dd, E := slices.Clone(lowpeak), slices.Clone(llb), slices.Clone(mlb), slices.Clone(iel), slices.Clone(alb)
	LPc := slices.Clone(lp2[bp-1:])
	m := min(min(len(llf), len(mlf)), min(len(hhf), min(cvt(fp.FMA(float64(len(lp2)), 0.25, 0.5)), cvt(fp.FMA(float64(len(iel)), 0.25, 0.5)))))
	E1, E2, E3 := rep4u8(llf, m), rep4u8(mlf, m), rep4u8(hhf, m)
	n4 := 4 * m
	if len(LPc) < n4 {
		LPc = append(LPc, make([]float64, n4-len(LPc))...)
	} else {
		LPc = LPc[:n4]
	}
	NL := len(LPc)
	Lc := make([]int, 0, len(L)+1)
	for _, v := range L {
		Lc = append(Lc, (1-bp)+v)
	}
	Lc = append(Lc, NL)
	R18 := make([]int, NL)
	RC := func(t int, sc float64) float64 { return ratioCalcVerse(t, A, B, C, Dd, E, LPc, sc) }
	hit := func(j int) bool {
		return LPc[j] == 1.0 || LPc[j-1] == 1.0 || E1[j] == 1 || E2[j] == 1 || E3[j] == 1
	}
	cnt, i7 := 0, 1
	for u := 0; u <= n784; u++ {
		s, e := Lc[u], Lc[u+1]
		if R18[0] != 0 {
			R18[cnt] = s
		} else {
			R18[0] = s
		}
		i1 := cnt + 1
		e4 := e - 4
		var R19 []int
		k38 := 1
		for {
			var t int
			if k38 >= 1 && k38 <= 8 {
				t = s + vaSteps[k38-1]
			} else {
				t = 16*k38 + s
			}
			if e <= t {
				if !(e4 <= i7) {
					i7 = t
				}
				break
			}
			if e4 <= i7 {
				break
			}
			acc := false
			if hit(t - 1) {
				acc = true
				if k38 == 2 {
					if hit(s + 47) {
						t1 := s + 48
						f1 := RC(t1, 1.0)
						s2 := s + 64
						f2 := RC(s2, 1.02)
						if f1 <= f2 {
							t = s2
						} else {
							t = t1
						}
					} else {
						t = s + 64
					}
				} else if k38 == 1 {
					if hit(s + 15) {
						t1 := s + 16
						f1 := RC(t1, 1.0)
						s2 := s + 32
						sc := 1.23
						if float64(bp-1+s2) <= float64(NL)*0.5 {
							sc = 1.25
						}
						f2 := RC(s2, sc)
						if f1 <= f2 {
							t = s2
						} else {
							t = t1
						}
					} else {
						t = s + 32
					}
				}
			}
			if acc {
				s = t
				R19 = append(R19, s)
				k38 = 1
			} else {
				k38++
			}
			i7 = t
			if !(k38 < 12) {
				break
			}
		}
		if len(R19) == 0 {
			cnt = i1
		} else {
			for j, v := range R19 {
				R18[i1+j] = v
			}
			cnt = cnt + len(R19) + 1
		}
	}
	out := make([]int, cnt)
	for i := 0; i < cnt; i++ {
		out[i] = R18[i] + bp - 1
	}
	return out
}

func candidateAdjust(cand []int, al, ll []float64) []int {
	C := append([]int(nil), cand...)
	n := len(C)
	N2 := len(al)
	lim := 4*N2 - 16
	for i := n - 1; i >= 1; i-- {
		if cand[i] > lim {
			C[i] = 0
		}
	}
	A4 := make([]float64, 4*N2)
	L4 := make([]float64, 4*N2)
	if N2 > 1 {
		copy(A4, rep4f(al, N2-1))
		copy(L4, rep4f(ll, N2-1))
	}
	NA := len(A4)
	if n > 1 {
		for i := n - 1; i >= 1; i-- {
			v := C[i]
			if 0 < v && v <= NA && A4[v-1] <= 0.32 && A4[v-2] <= 0.32 {
				C[i] = 0
			}
		}
		for i := n - 1; i >= 1; i-- {
			v := C[i]
			if 0 < v && v <= NA && (0.32 <= A4[v-1] && A4[v-1] < 0.56) && (0.32 <= A4[v-2] && A4[v-2] < 0.56) &&
				L4[v-1] <= 300.0 && L4[v-2] <= 300.0 {
				C[i] = 0
			}
		}
	}
	var out []int
	for _, v := range C {
		if 0 < v && v <= NA {
			out = append(out, v)
		}
	}
	if n >= 1 && len(out) > 0 {
		return out
	}
	return []int{0}
}

func rhythmPatternReject(cand []int, R []uint8) []int {
	C := append([]int(nil), cand...)
	n := len(C)
	var P []float64
	var Q, F []int
	for u := 1; u < n; u++ {
		v := C[u]
		if fp.Fnmsub(float64(len(R)), 0.25, float64(v)) < 32.0 {
			break
		}
		if v-C[u-1] != 32 {
			continue
		}
		c4 := 4 * v
		cnt := 0
		for t := c4 + 7; t < c4+47; t++ {
			if R[t-128] == R[t] {
				cnt++
			}
		}
		for t := c4 + 71; t < c4+111; t++ {
			if R[t-128] == R[t] {
				cnt++
			}
		}
		f := 0
		if u != 1 && u != n-1 {
			a, b := 0, 0
			for t := c4 - 49; t < c4-33; t++ {
				if R[t] == R[t+32] {
					a++
				}
			}
			for t := c4 - 113; t < c4-97; t++ {
				if R[t] == R[t+64] {
					b++
				}
			}
			if a < b {
				f = 1
			}
		}
		Q = append(Q, v)
		P = append(P, float64(cnt)*0.0125)
		F = append(F, f)
	}
	mean := 0.0
	if len(P) > 0 {
		mean = sum8(P) / float64(len(P))
	}
	if len(Q) == 0 {
		return C
	}
	for w := range Q {
		var D []int
		for i := range C {
			if C[i] == Q[w] {
				D = append(D, i+1)
			}
		}
		ok := true
		for _, d := range D {
			if C[d-1]-C[d-2] != 32 {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		var rej bool
		if w == 0 {
			rej = F[0] == 0 && mean < P[0]
		} else {
			th := 1.02
			if F[w] != 0 {
				th = 1.06
			}
			rej = th*mean < P[w]
		}
		if rej {
			for _, d := range D {
				C = append(C[:d-1], C[d:]...)
			}
		}
	}
	return C
}

func del0First(v []int) []int {
	k := 0
	for k < len(v) && v[k] == 0 {
		k++
	}
	if len(v) > 0 && k == len(v) {
		panic("phrase: delete_consecutive0_from_first on an all-zero array")
	}
	return v[k:]
}

func barRound(v, bp int) int {
	r := float64(float64(v-bp) * 0.25)
	h := 0.5
	if r < 0 {
		h = -0.5
	}
	return cvt(h+r) + 1
}

func addGenre1(Bn, RB, rawB, lowlevel, midpeak, hp32 []float64, c940, c960 []int, bp int) []int {
	A := sortDelete0(c940)
	for i := range A {
		A[i] = barRound(A[i], bp)
	}
	A = del0First(A)
	B := sortDelete0(c960)
	for i := range B {
		B[i] = barRound(B[i], bp)
	}
	B = del0First(B)
	for i := range B {
		flag := false
		v := B[i]
		for _, w := range A {
			d := v - w
			if d != 1 && d != -1 {
				continue
			}
			switch {
			case RB[v-1] < 1.5 || Bn[v-1] < 0.5:
				flag = true
				B[i], v = w, w
			case flag:
			case w-v == 1:
				flag = false
				if rawB[v-1] <= 0.5 && 1.8 <= rawB[w-1] {
					B[i], v = w, w
				}
			default:
				flag = false
			}
		}
	}
	H, _ := fsortDelete0Buf(midpeak)
	N := len(H)
	nb := sdiv(N, 4)
	B = append(B, shortBreak(lowlevel, midpeak, N, nb)...)
	out := append(append([]int(nil), B...), snareFillin(hp32, nb)...)
	s := append([]int(nil), out...)
	sort.Ints(s)
	for i := range s {
		for j := range s {
			if i != j && s[i] == s[j] {
				s[j] = 0
			}
		}
	}
	a8 := sortDelete0(s)
	for _, w := range A {
		for k := range a8 {
			if w == a8[k] {
				a8[k] = 0
			}
		}
	}
	out = sortDelete0(append(append([]int(nil), A...), a8...))
	a8 = sortDelete0(a8)
	n3 := len(out)
	Y := append([]int(nil), out...)
	if n3 > 1 {
		M := make([]int, n3)
		if len(a8) > 0 {
			for u := 1; u < n3; u++ {
				if containsInt(a8, out[u]) {
					M[u] = 1
				}
			}
		}
		shift := 0
		for u := 1; u < n3; u++ {
			j := u - shift
			y := Y[j]
			d1 := y - Y[j-1]
			r1 := srem(d1, 4)
			d2, r2 := 0, 0
			if u < n3-1 {
				d2 = Y[j+1] - y
				r2 = srem(d2, 4)
			}
			if !(M[u] == 1 && r1 != 0 && u != n3-1) {
				continue
			}
			k := 0
			if d1 == 1 || d2 == 1 {
				k = 2
			} else {
				f := rawB[y-1]
				if !(f <= 0.83) || ((d1 == 2 || r1 == 2) && d2 == 2) {
					k = 2
				}
			}
			u32 := func(x int) uint32 { return uint32(int32(x)) }
			if u32(d1) < 4 || r1 != 3 || u32(d2) < 4 || r2 != 1 || rawB[y-1] > 0.83 || rawB[y]*rawB[y-1] < 0.9 {
				if k == 2 {
					Y = append(Y[:j], Y[j+1:]...)
					shift++
				}
			} else {
				Y[j] = y + 1
			}
		}
	}
	if len(Y) > 0 && len(Bn)-4 < Y[len(Y)-1] {
		Y = Y[:len(Y)-1]
	}
	for i := range Y {
		Y[i] = (bp - 4) + Y[i]*4
	}
	return Y
}
