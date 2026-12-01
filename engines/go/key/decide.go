package key

// ! BeatAnalyzer_2_0::QSort @10114a764
func qsort(a []float32, ix []int, lo, hi int) {
	for {
		x := a[(lo+hi)/2]
		i, j := lo, hi
		for {
			for i <= hi && a[i] > x {
				i++
			}
			for j >= lo && x > a[j] {
				j--
			}
			if i >= j {
				break
			}
			a[i], a[j] = a[j], a[i]
			ix[i], ix[j] = ix[j], ix[i]
			i++
			j--
			if !(i <= hi && i >= lo) {
				break
			}
		}
		if lo < i-1 {
			qsort(a, ix, lo, i-1)
		}
		lo = j + 1
		if !(lo < hi) {
			return
		}
	}
}

// ! QSort2_Ascend @10114a8ec
func qsort2Ascend(ix []int, lo, hi int) {
	for {
		x := ix[(lo+hi)/2]
		i, j := lo, hi
		for {
			for ix[i] < x {
				i++
			}
			for x < ix[j] {
				j--
			}
			if i >= j {
				break
			}
			ix[i], ix[j] = ix[j], ix[i]
			i++
			j--
		}
		if i-1 > lo {
			qsort2Ascend(ix, lo, i-1)
		}
		lo = j + 1
		if !(lo < hi) {
			return
		}
	}
}

// ! QSort3 @10114a9a0
func qsort3(a []float32, ix []int, lo, hi int) {
	qsort(a, ix, lo, hi)
	cnt := 0
	for i := lo; i < hi; i++ {
		if a[i] == a[i+1] {
			cnt++
		} else if cnt != 0 {
			qsort2Ascend(ix, i-cnt, i)
			cnt = 0
		}
	}
	if cnt != 0 {
		qsort2Ascend(ix, hi-cnt, hi)
	}
}

var majDeg = [7]int{0, 2, 4, 5, 7, 9, 11}
var minDeg = [7]int{0, 2, 3, 5, 7, 8, 10}

// ! @0x10114de94
var degT = func() (t [24][7]int) {
	for k := 0; k < 24; k++ {
		d := majDeg
		if k >= 12 {
			d = minDeg
		}
		for j := 0; j < 7; j++ {
			t[k][j] = (k%12+d[j])%12 + 1
		}
	}
	return
}()

// ! harmonic_mixing_table @0x1037e65b0
var hmt = [24]int{22, 17, 12, 19, 14, 21, 16, 23, 18, 13, 20, 15, 7, 2, 9, 4, 11, 6, 1, 8, 3, 10, 5, 0}

type tableSet struct {
	hasShortBlock bool
	t1M, t1m      *[2][5]uint32
	t3, t4, t5    *[2][7]uint32
	window        bool
}

var tables1 = tableSet{hasShortBlock: true, t1M: &tabT1MAJ, t1m: &tabT1MIN, t3: &tabT3, t4: &tabT4, t5: &tabT5}
var tables2 = tableSet{t1M: &tabT1MAJ2, t1m: &tabT1MIN2, t3: &tabT32, t4: &tabT4, t5: &tabT52, window: true}

func codeOf(i2 int, idx []int) int {
	c := idx[i2/2]
	if i2&1 == 1 {
		c += 12
	}
	return c
}

type ranks [13]int

func newRanks(idx []int) (r ranks) {
	for k, p := range idx {
		r[p+1] = k
	}
	return
}

func (r *ranks) of(pc int) int { return r[pc] }

type decision struct {
	best0, second0 int
	harm, rel      bool
	i24            [24]int
	idx            [12]int
	key1, key2     int
	minorEv        bool
	res            int
	shortcut       int
	third          bool
	top, top2      int
}

func globalDecision(chroma [12]float32, short bool, ts tableSet) *decision {
	d := &decision{shortcut: -1, top2: -1}
	a := chroma
	idx := d.idx[:]
	for i := range idx {
		idx[i] = i
	}
	qsort3(a[:], idx, 0, 11)
	R := newRanks(idx)
	s := 0
	if short {
		s = 1
	}
	var sc [10]float32
	for k := 0; k < 5; k++ {
		r := idx[k]
		mj := f32bits(ts.t1M[s][k])
		mn := f32bits(ts.t1m[s][k])
		tm, tn := degT[r], degT[r+12]
		for m := 0; m < 7; m++ {
			q := idx[m] + 1
			for _, td := range degTabs(ts) {
				if tm[td.deg] == q {
					mj = add(mj, f32bits(td.tab[s][m]))
					break
				}
			}
			for _, td := range degTabs(ts) {
				if tn[td.deg] == q {
					mn = add(mn, f32bits(td.tab[s][m]))
					break
				}
			}
		}
		sc[2*k], sc[2*k+1] = mj, mn
	}
	i10 := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	ss := sc
	qsort3(ss[:], i10, 0, 9)
	key1, key2 := codeOf(i10[0], idx), codeOf(i10[1], idx)
	d.key1, d.key2 = key1, key2

	res := key1
	if ts.hasShortBlock && short && (key2-12 == key1 || key2+12 == key1) {
		mi, ma := key2, key1
		if key1 > 11 {
			mi, ma = key1, key2
		}
		res = mi
		r3M, r3m := R.of(degT[ma][2]), R.of(degT[mi][2])
		if r3m >= 3 && r3M+2 < r3m {
			r6M, r7M, r6m, r7m := R.of(degT[ma][5]), R.of(degT[ma][6]), R.of(degT[mi][5]), R.of(degT[mi][6])
			if !(r6m+r3m+r7m <= r3M+2+r6M+r7M) {
				res = ma
			}
		}
	}
	d.res = res
	k2 := key2
	Tr, Tk := &degT[res], &degT[k2]

	minorEv := false
	if res+12 == k2 {
		a3, b3 := R.of(Tr[2]), R.of(Tk[2])
		c6, d6 := R.of(Tr[5]), R.of(Tk[5])
		e7, f7 := R.of(Tr[6]), R.of(Tk[6])
		if ts.window {
			minorEv = b3 < a3 || d6 < c6 || f7 < e7
		} else if !(a3 <= b3 && c6 <= d6 && e7 <= f7) {
			cnt := b2i(b3 < a3) + b2i(d6 < c6) + b2i(f7 < e7)
			minorEv = cnt > 1 || d6+b3+f7 < c6+a3+e7
		}
	}
	d.minorEv = minorEv
	harm := false
	if ts.window {
		harm = harmRelatedW(res, k2)
	} else {
		harm = harmRelated(res, k2)
	}
	d.harm = harm

	sumOf := func(t *[7]int, js ...int) int {
		v := 0
		for _, j := range js {
			v += R.of(t[j])
		}
		return v
	}
	all := []int{0, 1, 2, 3, 4, 5, 6}
	rel := false
	if idx[0] == k2-12 {
		sumR, sumK := sumOf(Tr, all...), sumOf(Tk, all...)
		d4 := sumOf(Tk, 0, 1, 2, 4) - sumOf(Tr, 0, 1, 2, 4)
		thr := 6
		if res > 11 {
			thr = 8
		}
		u := sumOf(Tr, 0, 2, 4)
		d87 := sumOf(Tk, 0, 2, 4) - u
		d132 := sumK - sumR
		s67 := (R.of(Tk[5]) - R.of(Tr[5])) + (R.of(Tk[6]) - R.of(Tr[6]))
		r0 := R.of(Tr[0])
		if ts.window {
			t := 4
			if r0 < 3 {
				t = 2
			} else if r0 == 3 {
				t = 3
			}
			if d4 < thr && (u >= 8 || d87 <= 5) {
				big := b2i(d132 > t) + b2i(d87 > t) + b2i(s67 > t)
				if harm {
					rel = big < 2
				} else {
					rel = big < 3
				}
			}
		} else if d4 < thr && (u > 7 || d87 < 5) {
			var t int
			switch {
			case k2-12 == res || k2+12 == res:
				t = 0
			case r0 < 2:
				t = 2
			case r0 == 2:
				t = 3
			default:
				t = 4
			}
			if harm {
				rel = d132 <= t && d87 <= t && s67 <= t
			} else if t < d132 && t < d87 {
				rel = s67 <= t
			} else {
				rel = true
			}
		}
	}
	d.rel = rel

	third, keep := false, false
	if idx[1] == k2-12 || idx[2] == k2-12 {
		d132 := sumOf(Tk, all...) - sumOf(Tr, all...)
		d60 := sumOf(Tk, 0, 2, 4) - sumOf(Tr, 0, 2, 4)
		d96 := sumOf(Tk, 5, 6) - sumOf(Tr, 5, 6)
		switch {
		case d132 < 0 && d60 < 0 && d96 < 0:
			keep = true
		case d132 > 0 && d60 > 0 && d96 > 0:
		case d132 < 5 && d96 < 5:
			if d60+d132+d96 < 4 && d60 < 1 {
				s8 := sumOf(Tk, 0, 1, 2, 4) - sumOf(Tr, 0, 1, 2, 4)
				third = d60 < -4 || s8 < -4
			}
		default:
			if (d96 < 1 || d132 < 1) && d60 < -5 {
				third = d60+d132+d96 < 4
			}
		}
	}
	d.third = third
	best, second := k2, res
	if keep || minorEv || rel || third {
		best, second = res, k2
	}
	d.best0, d.second0 = best, second

	var W, cC, cD [24]float32
	for k := 0; k < 24; k++ {
		for j := 0; j < 7; j++ {
			r1 := R.of(degT[k][j]) + 1
			W[k] = add(W[k], f32bits(degW[j][r1-1]))
			v := float32(r1)
			if j == 0 || j == 2 || j == 4 {
				cC[k] = add(cC[k], v)
			}
			cD[k] = add(cD[k], v)
		}
	}
	Ws := W
	i24 := d.i24[:]
	for i := range i24 {
		i24[i] = i
	}
	qsort3(Ws[:], i24, 0, 23)
	for i, j := 0, 23; i < j; i, j = i+1, j-1 {
		Ws[i], Ws[j] = Ws[j], Ws[i]
		i24[i], i24[j] = i24[j], i24[i]
	}
	for i := 0; i < 23; i++ {
		if Ws[i] == Ws[i+1] && i24[i] > i24[i+1] {
			i24[i], i24[i+1] = i24[i+1], i24[i]
			Ws[i], Ws[i+1] = Ws[i+1], Ws[i]
		}
	}
	var S5 [5]float32
	if !ts.window {
		var b [5]float32
		for i := range b {
			b[i] = f32bits(base5[i])
		}
		S5 = harmonic5(i24, 12, b)
	} else {
		c := i24[:5]
		mC := cMin(&cC, c)
		switch {
		case c[0] >= 12 && contains(c[1:], c[0]-12) && cMin(&cD, c) == cD[c[0]] && mC == cC[c[0]] && c[0] == second:
			d.shortcut = c[0]
		case c[0] == c[1]-12 && mC == cC[c[1]]:
			d.shortcut = c[1]
		}
		if d.shortcut >= 0 {
			d.top = d.shortcut
			return d
		}
		S5 = harmonic5(i24, 5, [5]float32{5, 4, 3, 2, 1})
	}
	i5 := []int{0, 1, 2, 3, 4}
	qsort3(S5[:], i5, 0, 4)
	d.top, d.top2 = i24[i5[0]], i24[i5[1]]
	return d
}

type degTab struct {
	deg int
	tab *[2][7]uint32
}

func degTabs(ts tableSet) [3]degTab {
	return [3]degTab{{deg: 2, tab: ts.t3}, {deg: 3, tab: ts.t4}, {deg: 4, tab: ts.t5}}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func cMin(arr *[24]float32, c []int) float32 {
	m := arr[c[0]]
	for _, k := range c[1:] {
		if !(m <= arr[k]) {
			m = arr[k]
		}
	}
	return m
}

func harmonic5(i24 []int, nscan int, base [5]float32) (S5 [5]float32) {
	for i := 0; i < 5; i++ {
		kc := i24[i]
		h := hmt[kc]
		flag := false
		for m := 0; m < nscan; m++ {
			q := i24[m]
			hq := hmt[q]
			adj := (kc != 16 && hq-1 == h) || (kc != 2 && hq+1 == h) ||
				(hq+11 == h && (h == 11 || h == 23)) || (hq-11 == h && (h == 0 || h == 12))
			switch {
			case adj:
				if kc < 12 || flag {
					S5[i] = add(S5[i], 1)
				} else {
					S5[i] = add(S5[i], f32bits(f16))
				}
				if kc >= 12 {
					flag = true
				}
			case hq+12 == h || hq-12 == h:
				S5[i] = add(S5[i], 1.5)
			case q-12 == kc || q+12 == kc:
				S5[i] = add(S5[i], 3)
			}
		}
		S5[i] = add(S5[i], base[i])
	}
	return
}

func harmRelatedW(res, k2 int) bool {
	h1, h2 := hmt[res], hmt[k2]
	if !((res == 16 || h2-1 != h1) && (res == 2 || h2+1 != h1)) {
		return true
	}
	if h2+11 == h1 && (h1 == 11 || h1 == 23) {
		return true
	}
	if h2-11 == h1 {
		return res == 23 || res == 2
	}
	return false
}

func harmRelated(res, k2 int) bool {
	h1, h2 := hmt[res], hmt[k2]
	if !((res == 16 || h2-1 != h1) && (res == 2 || h2+1 != h1)) {
		return true
	}
	if (h2+11 == h1 && (h1 == 11 || h1 == 23)) || (h2-11 == h1 && (h1 == 0 || h1 == 12)) {
		return true
	}
	if res-12 < 12 && 0 <= res-12 && k2 < 12 {
		if (h2-13 == h1 && res != 16) || (res != 2 && h2-11 == h1) {
			return true
		}
		if h2-1 == h1 && (h1 == 11 || h1 == 23) {
			return true
		}
		if h2-23 == h1 {
			return res == 23 || res == 2
		}
		return false
	}
	if res < 12 && 0 <= k2-12 && k2-12 < 12 {
		h0 := h1 - 12
		if (h0 != 11 && h2-1 == h0) || (h0 != 12 && h2 == h1-13) {
			return true
		}
		if h2 == h1-23 {
			return h1 == 23 || h1 == 35
		}
		if h2 != h1-1 {
			return false
		}
		return h1 == 12 || h0 == 12
	}
	return false
}

// ! 0x101153858..0x101159b50
func windowVotes(X2 []float32, nfr, hop int, sr8 float32, short bool) (votes []int) {
	hopf := float32(hop)
	L := int(trunc32(div(mul(sr8, 30), hopf)))
	s8 := div(mul(sr8, 10), hopf)
	nwin := int(trunc32(div(float32(nfr-L), truncF(s8))))
	step := int(trunc32(s8))
	if nwin < 1 {
		return nil
	}
	end := L
	for w := 0; w < nwin; w++ {
		end += step
		if end >= nfr {
			break
		}
		start := step * (w + 1)
		ch := octaveSum(X2, nfr, start, L)
		d := globalDecision(ch, short, tables2)
		if d.top == d.second0 && (d.top%12 == d.idx[0] || d.top%12 == d.idx[1]) {
			votes = append(votes, d.top)
		}
	}
	return votes
}

// ! 0x101159b54..0x10115a65c
func arbitrate(g *decision, votes []int) (int, int) {
	var hist [24]int
	for _, v := range votes {
		hist[v]++
	}
	M := 24
	if len(votes) > 0 {
		mx := 0
		if hist[0] >= 1 {
			M, mx = 0, hist[0]
		}
		for i := 1; i < 24; i++ {
			if mx < hist[i] {
				M = i
			}
			if mx <= hist[i] {
				mx = hist[i]
			}
		}
	}
	idx := g.idx[:]
	R0 := map[int]int{}
	for r, p := range idx {
		R0[p] = r
	}
	R := newRanks(idx)
	sec0, best0, top, top2 := g.second0, g.best0, g.top, g.top2
	sum7 := func(k int) int {
		v := 0
		for j := 0; j < 7; j++ {
			v += R.of(degT[k][j])
		}
		return v
	}
	sA, sB, sC := sum7(sec0), sum7(idx[0]), sum7(idx[0]+12)
	k3 := sec0
	if sA > sB {
		k3 = idx[0]
	}
	if min(sA, sB) > sC {
		k3 = idx[0] + 12
	}
	Mroot := M
	if 0 <= M-12 && M-12 < 12 {
		Mroot = M - 12
	}
	S := map[int]bool{sec0 % 12: true, best0 % 12: true, top % 12: true, pmod12(top2): true, k3 % 12: true, Mroot: true}
	var tri []int
	for k := 0; k < 24; k++ {
		if S[degT[k][0]-1] && S[degT[k][2]-1] && S[degT[k][4]-1] {
			tri = append(tri, k)
		}
	}
	rA, rM := R0[sec0%12], R0[Mroot]
	stageC := func() int {
		if best0 == k3 && best0 == top {
			return best0
		}
		return sec0
	}
	stageB := func() int {
		if rM > 3 && M != best0 {
			return M
		}
		if M == top || M == top2 || M == k3 {
			return M
		}
		return stageC()
	}
	stageA := func(w10 int) int {
		for _, e := range tri {
			if e == M {
				w10 = M
			}
		}
		if w10 < 24 {
			return w10
		}
		if M > 23 {
			return sec0
		}
		if sec0 != M {
			return stageB()
		}
		if sec0 == top || sec0 == top2 || sec0 == k3 {
			return sec0
		}
		return stageC()
	}
	var key int
	switch {
	case sec0 == M || (sec0 == top && rA < 2) || (sec0 == top2 && rA < 2):
		key = stageA(sec0)
	case len(tri) == 0:
		if M <= 23 {
			key = stageB()
		} else {
			key = sec0
		}
	case rA <= 2:
		w := 24
		if contains(tri, sec0) {
			w = sec0
		}
		key = stageA(w)
	default:
		key = stageA(24)
	}
	return key, best0
}

func pmod12(v int) int { return ((v % 12) + 12) % 12 }
