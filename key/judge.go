package key

var (
	offMaj = [6]int{12, 7, 5, 21, 16, 14}   // ! @0x10382c634
	offMin = [6]int{-12, 7, 5, -9, -2, -4}  // ! @0x10382c604
	thrMaj = [6]int{24, 11, 11, 23, 23, 23} // ! @0x10382c61c
	thrMin = [6]int{24, 23, 23, 11, 11, 11} // ! @0x10382c5ec
	wgt    = [6]int{1, 2, 2, 3, 3, 3}       // ! @0x10382c64c
)

var (
	c0_26 = f64bits(0x3fd0a3d70a3d70a4)
	c0_6  = f64bits(0x3fe3333333333333)
	c0_64 = f64bits(0x3fe47ae147ae147b)
	c0_7  = f64bits(0x3fe6666666666666)
	c1_06 = f64bits(0x3ff0f5c28f5c28f6)
	c1_1  = f64bits(0x3ff199999999999a)
	c1_2  = f64bits(0x3ff3333333333333)
	c1_23 = f64bits(0x3ff3ae147ae147ae)
	c1_3  = f64bits(0x3ff4cccccccccccd)
	c1_39 = f64bits(0x3ff63d70a3d70a3d)
	c1_4  = f64bits(0x3ff6666666666666)
	c1_47 = f64bits(0x3ff7851eb851eb85)
	c1_55 = f64bits(0x3ff8cccccccccccd)
	c1_6  = f64bits(0x3ff999999999999a)
	c1_7  = f64bits(0x3ffb333333333333)
	c1_8  = f64bits(0x3ffccccccccccccd)
	c2_1  = f64bits(0x4000cccccccccccd)
	c2_6  = f64bits(0x4004cccccccccccd)
	c2_7  = f64bits(0x400599999999999a)
	c3_8  = f64bits(0x400e666666666666)
	c4_1  = f64bits(0x4010666666666666)
	c4_2  = f64bits(0x4010cccccccccccd)
	c8_4  = f64bits(0x4020cccccccccccd)
)

type judgeState struct {
	bpm                                  float32
	cnt5, top5                           [5]int
	doshu12, doshu13                     int
	dt2, keyNo1, keyNo2                  int
	finalKey, key1Current, key2Current   int
	fixFlg, judgeType, preFinal, pt      int
	heiko12, heiko13                     int
	k1, k2, keyChk                       int
	key0, newAlgoSkip                    int
	key1, key2, key3                     int
	keys                                 []int
	lenKeys                              int
	minor1, minor2                       int
	pCnt12, pCnt21, pCnt31               int
	pCnt13, pCnt23, pCnt32               int
	pScAdd, scores, scores5, scoresTotal [3]int
	preFinal0, preJudgeT                 int
	rKs12, rKs13, rKs21                  float32
	rT12all, rT1all                      float32
	rdp                                  float32
	st2ndV, stMaxV                       float32
	stMax                                int
	top12r, top13r, top23r               float32
	tot                                  [4]int
}

func relKey(k int) int {
	if k < 12 {
		v := k + 21
		if v > 23 {
			v -= 12
		}
		return v
	}
	v := k - 9
	if v > 11 {
		v -= 12
	}
	return v
}

func dropAt(L, C []int, v int, idxs []int) ([]int, []int) {
	for _, i := range idxs {
		if L[i] == v {
			L = append(L[:i:i], L[i+1:]...)
			C = append(C[:i:i], C[i+1:]...)
			L = append(L, 30)
			C = append(C, 0)
		}
	}
	return L, C
}

func countOf(a []int, v int) int {
	n := 0
	for _, x := range a {
		if x == v {
			n++
		}
	}
	return n
}

// ! Key_judge_with_keys @101bfdb40 -> KeyJudge_step_1 @101bfe3e4 -> KeyJudge_step_2toFinal @101bff9a4;
// ! labels are code offsets inside each function
func Judge(key, second, nseg int, flag bool, segs [][2]int, bpm float32) int {
	g := &judgeState{}
	return g.judge(key, second, nseg, flag, segs, bpm)
}

func (g *judgeState) judge(key, second, nseg int, flag bool, segs [][2]int, bpm float32) int {
	g.bpm = bpm
	g.key1Current, g.key2Current = key, second
	if nseg < 9 || !flag {
		g.newAlgoSkip = 1
		g.finalKey = g.key1Current
		return g.step2()
	}
	g.keyChk = relKey(second)
	g.lenKeys = nseg
	g.key0 = second
	a0 := make([]int, nseg)
	for i := range a0 {
		a0[i] = segs[i][0]
	}
	g.keys = a0
	var hist [24]int
	for _, k := range a0 {
		hist[k]++
	}
	var top, cnt [7]int
	for r := 0; r < 7; r++ {
		best, bi := hist[0], 0
		for i := 1; i < 24; i++ {
			if best < hist[i] {
				bi = i
			}
			if !(best > hist[i]) {
				best = hist[i]
			}
		}
		top[r] = bi
		if best != 0 {
			cnt[r] = best
		} else {
			cnt[r] = 30
		}
		hist[bi] = 0
	}
	var t, c [5]int
	if g.key1Current == top[0] {
		copy(t[:], top[:5])
		copy(c[:], cnt[:5])
	} else {
		rk := relKey(top[0])
		c0 := cnt[0] + countOf(a0, rk)
		L := append(append([]int{}, top[1:]...), 30)
		C := append(append([]int{}, cnt[1:]...), 0)
		L, C = dropAt(L, C, rk, []int{0, 1, 2, 3})
		p1, cp1 := L[0], C[0]
		rk1 := relKey(p1)
		c1 := cp1 + countOf(a0, rk1)
		rest, crest := append([]int{}, L[1:]...), append([]int{}, C[1:]...)
		rest, crest = dropAt(rest, crest, rk1, []int{0, 1, 2})
		g.key0 = p1
		g.keyChk = rk1
		if c0 >= c1 {
			t = [5]int{top[0], p1, rest[0], rest[1], rest[2]}
			c = [5]int{c0, c1, crest[0], crest[1], crest[2]}
		} else {
			t = [5]int{top[1], top[0], rest[0], rest[1], rest[2]}
			c = [5]int{c1, c0, crest[0], crest[1], crest[2]}
		}
	}
	g.top5, g.cnt5 = t, c
	g.rT1all = div(float32(c[0]), float32(nseg))
	g.rT12all = div(add(float32(c[1]), float32(c[0])), float32(nseg))
	g.step1()
	return g.step2()
}

func in3(v int, a ...int) bool {
	for _, x := range a {
		if v == x {
			return true
		}
	}
	return false
}

func sdiv(a, b int) int { return a / b }

func (g *judgeState) step1() {
	if g.newAlgoSkip != 0 {
		return
	}
	t, kc := g.top5, g.key1Current
	g.scores, g.scores5 = [3]int{}, [3]int{}
	g.tot[3] = 1
	for i := 0; i < 4; i++ {
		k0 := t[i]
		if i == 3 {
			k0 = kc
		}
		g.key0 = k0
		if i < 3 {
			off, thr := &offMaj, &thrMaj
			if k0 > 11 {
				off, thr = &offMin, &thrMin
			}
			var oth []int
			for j := 0; j < 3; j++ {
				if j != i {
					oth = append(oth, t[j])
				}
			}
			for j := 0; j < 6; j++ {
				r := k0 + off[j]
				if r > thr[j] {
					r -= 12
				}
				w := wgt[j]
				isOth := in3(r, oth...)
				if isOth {
					g.scores[i] += w
					g.scores5[i] += w
				} else if r == t[3] || r == t[4] {
					g.scores5[i] += w
				}
				if isOth || r == kc {
					g.tot[i] += w
				}
			}
			g.k1, g.k2 = off[5], thr[5]
		} else {
			var rel [6][2]int
			if k0 <= 11 {
				rel = [6][2]int{{k0 + 12, 1}, {k0 + pick(k0 > 4, -5, 7), 2}, {k0 + pick(k0 > 6, -7, 5), 2},
					{k0 + pick(k0 > 2, 9, 21), 3}, {k0 + pick(k0 > 7, 4, 16), 3}, {k0 + pick(k0 > 9, 2, 14), 3}}
				g.k1, g.k2 = 14, 23
			} else {
				rel = [6][2]int{{k0 + pick(k0 > 36, -24, -12), 1}, {k0 + pick(k0 > 16, -5, 7), 2},
					{k0 + pick(k0 > 18, -7, 5), 2}, {k0 + pick(k0 > 20, -21, -9), 3},
					{k0 + pick(k0 > 13, -14, -2), 3}, {k0 + pick(k0 > 15, -16, -4), 3}}
				g.k1, g.k2 = -4, 11
			}
			for _, rw := range rel {
				if in3(rw[0], t[0], t[1], t[2]) {
					g.tot[3] += rw[1]
				}
			}
		}
	}
	g.key1, g.key2, g.key3 = t[0], t[1], t[2]
	k1, k2, k3 := t[0], t[1], t[2]
	a := g.keys
	n := g.lenKeys
	var n1, n2, n3 int
	if a[0] == k1 {
		n1 = 1
	} else {
		n2 = b2i(a[0] == k2)
		n3 = b2i(a[0] != k2 && a[0] == k3)
	}
	for i := 1; i < n; i++ {
		x, p := a[i], a[i-1]
		switch {
		case x == k1 && p != k1:
			n1++
		case x == k2 && p != k2:
			n2++
		case x == k3 && p != k3:
			n3++
		}
	}
	g.dt2 = n2 + n1 + n3
	var pc21, pc31, pc12, pc32, pc13, pc23 int
	if n > 2 {
		for i := 0; i < n-2; i++ {
			if a[i] == k2 && a[i+1] == k1 && a[i+2] != k2 {
				pc21++
			} else if a[i] == k3 && a[i+1] == k1 && a[i+2] != k3 {
				pc31++
			}
		}
		for i := 0; i < n-2; i++ {
			if a[i] == k1 && a[i+1] == k2 && a[i+2] != k1 {
				pc12++
			} else if a[i] == k3 && a[i+1] == k2 && a[i+2] != k3 {
				pc32++
			}
		}
		for i := 0; i < n-2; i++ {
			if a[i] == k1 && a[i+1] == k3 && a[i+2] != k1 {
				pc13++
			} else if a[i] == k2 && a[i+1] == k3 && a[i+2] != k2 {
				pc23++
			}
		}
	}
	g.pCnt21, g.pCnt31, g.pCnt12, g.pCnt32, g.pCnt13, g.pCnt23 = pc21, pc31, pc12, pc32, pc13, pc23
	c0, c1, c2 := g.cnt5[0], g.cnt5[1], g.cnt5[2]
	d0, d1, d2 := float32(nz1(c0)), float32(nz1(c1)), float32(nz1(c2))
	g.keyNo1, g.keyNo2 = 1, 2
	if div(float32(pc21), d1) >= div(float32(pc12), d0) {
		if !(div(float32(pc31), d2) >= div(float32(pc13), d0)) {
			g.keyNo1, g.keyNo2 = 3, 1
		}
	} else {
		if div(float32(pc32), d2) >= div(float32(pc23), d1) {
			g.keyNo1, g.keyNo2 = 2, 3
		} else {
			g.keyNo1 = 3
		}
	}
	g.pScAdd = [3]int{pc31 + pc21, pc32 + pc12, pc23 + pc13}
	pt := g.pScAdd[0] + g.pScAdd[1] + g.pScAdd[2]
	g.pt = nz1(pt)
	g.rdp = div(float32(g.dt2), float32(g.pt))
	if c1 != 0 {
		g.top12r = div(float32(c0), float32(c1))
	}
	if c2 != 0 {
		g.top13r = div(float32(c0), float32(c2))
		g.top23r = div(float32(c1), float32(c2))
	}
	if k1 >= 12 {
		g.minor1 = 1
	}
	if k2 >= 12 {
		g.minor2 = 1
	}
	v := k1 + pick(g.minor1 == 1, -12, 12)
	g.doshu12 = b2i(wrap24(v) == k2)
	if g.minor1 == 1 {
		g.k1, g.k2 = -12, 24
		v = k1 - 12
	} else {
		v = k1 + 12
	}
	g.doshu13 = b2i(wrap24(v) == k3)
	v = k2 + pick(g.minor2 == 1, -12, 12)
	pk2 := wrap24(v)
	rk1 := relKey(k1)
	g.keyChk = pk2
	g.heiko12 = b2i(rk1 == k2)
	g.heiko13 = 0
	if g.minor1 == 1 {
		g.k1, g.k2 = -9, 11
	} else {
		g.k1, g.k2 = 21, 23
	}
	g.keyChk = rk1
	if rk1 == k3 {
		g.heiko13 = 1
	}
	st1 := g.scores5[0] + g.scores[0] + g.tot[0]
	st2 := g.scores5[1] + g.scores[1] + g.tot[1]
	st3 := g.scores5[2] + g.scores[2] + g.tot[2]
	g.scoresTotal = [3]int{st1, st2, st3}
	F1, F2, F3 := float32(st1), float32(st2), float32(st3)
	g.rKs12, g.rKs21, g.rKs13 = F1, F2, F1
	s4, s3 := F2, F3
	if st1 != 0 {
		s4 = div(F2, F1)
		g.rKs21 = s4
		s3 = div(F3, F1)
	}
	s5, s7 := F1, F3
	if st2 != 0 {
		s5 = div(F1, F2)
		g.rKs12 = s5
		s7 = div(F3, F2)
	}
	s6 := F1
	if st3 != 0 {
		s6 = div(F1, F3)
		g.rKs13 = s6
	}
	g.stMax = 1
	rdp := g.rdp
	var w12, w13, w19 int
	var smax, s2nd float32
	var lab string
	if st1 < st2 {
		if st2 < st3 {
			g.stMax, g.stMaxV = 3, F3
			w12, w13, smax, s2nd = 1, 3, F3, F2
			g.st2ndV = F2
			w19 = 0
			lab = "1d4"
		} else {
			g.stMax, g.stMaxV, g.st2ndV = 2, F2, F1
			if st1 >= st3 {
				w12, w19, w13, smax, s2nd = 0, 1, 2, F2, F1
				lab = "330"
			} else {
				w12, w19, w13, smax, s2nd = 0, 0, 2, F2, F3
				g.st2ndV = F3
				lab = "1d4"
			}
		}
	} else {
		if st1 < st3 {
			w12, w13 = 0, 3
			g.stMax, g.stMaxV, g.st2ndV = 3, F3, F1
			g.preFinal, g.preJudgeT, g.preFinal0 = 0, 0, 0
			smax, s2nd = F3, F1
			if rdp >= 4 {
				lab = "340"
			} else {
				w19 = 1
				lab = "240"
			}
		} else {
			g.stMaxV = F1
			w13, w12, w19 = 1, 1, 0
			if st2 >= st3 {
				smax, s2nd = F1, F2
			} else {
				w12 = 0
				smax, s2nd = F1, F3
			}
			g.st2ndV = s2nd
			lab = "1d4"
		}
	}
	if lab == "1d4" || lab == "330" {
		if rdp >= 4 {
			lab = "340"
		} else {
			lab = "1e4"
		}
	}
	var w0, w8, w14, w15 int
	w16i, w17i := st1, st2
	sc50, sc51 := g.scores5[0], g.scores5[1]
	kcur := g.key1Current
	f := func(x float32) float64 { return float64(x) }
	for {
		switch lab {
		case "1e4":
			if w13 == 3 {
				lab = "240"
				continue
			}
			if w13 != 2 {
				w13, w0, lab = 1, 0x83, "3a8"
				continue
			}
			if g.keyNo1 == 2 || g.keyNo2 == 2 {
				lab = "478"
				continue
			}
			w13, w0 = 2, 0x83
			if f(s4) <= c1_2 || sc51 <= sc50 {
				lab = "3a8"
				continue
			}
			w0, lab = 0x7a, "504"
		case "240":
			w0 = 0x83
			if f(rdp) >= c2_6 {
				w13, lab = 3, "3a8"
				continue
			}
			w8 = 1
			g.preFinal0 = 1
			g.preJudgeT = w0
			if w19 != 0 && f(s3) > c1_4 {
				lab = "2b8"
				continue
			}
			if w12 != 0 && f(s7) > c1_4 {
				w12, lab = 1, "2b8"
				continue
			}
			w13, w0, lab = 3, 0x83, "3bc"
		case "2b8":
			w8, w13 = 0, 3
			g.preFinal0 = 3
			w0 = 0x85
			g.preJudgeT = 0x85
			g.preFinal = 3
			w15, w14 = w8, 3
			if kcur != g.key1 || g.top13r >= 4 {
				lab = "598"
				continue
			}
			lab = pickS(f(s6) > c1_6, "44c", "598")
		case "340":
			w8 = 1
			g.preFinal0 = 1
			w0 = 0x65
			g.preJudgeT = 0x65
			if rdp >= 4 {
				lab = "3bc"
				continue
			}
			w8, w14 = 0, 4
			g.preFinal0 = 4
			w0 = 0x68
			g.preJudgeT = 0x68
			g.preFinal = 4
			w15, lab = 1, "598"
		case "3a8":
			w8 = 1
			g.preFinal0 = 1
			g.preJudgeT = w0
			lab = "3bc"
		case "3bc":
			w8 = 1
			g.preFinal = 1
			if kcur == g.key2 && f(g.top12r) < c1_1 && s4 > 0.75 {
				lab = "44c"
				continue
			}
			w15, w8 = 0, 1
			w14 = 1
			if kcur != g.key3 || g.top13r >= 4 {
				lab = "598"
				continue
			}
			lab = pickS(f(s3) <= c1_6, "598", "44c")
		case "44c":
			w8, w14 = 0, 4
			g.preFinal = 4
			w0 += 1000
			g.preJudgeT = w0
			w15, lab = 1, "598"
		case "478":
			if g.pScAdd[0] == 0 {
				g.pScAdd[0] = 1
			}
			w13 = g.pScAdd[0]
			if !(w19 != 0 && f(s4) < c1_2) {
				w0, lab = 0x70, "504"
				continue
			}
			s6 = float32(sdiv(g.pScAdd[1], w13))
			w0 = 0x70
			if f(s6) >= c1_1 || w13 <= 5 {
				lab = "504"
				continue
			}
			w13, w0, lab = 2, 0x6f, "3a8"
		case "504":
			w14 = 2
			g.preFinal0 = 2
			g.preJudgeT = w0
			g.preFinal = 2
			if kcur != g.key1 {
				w8, w15, w13, lab = 0, 0, 2, "598"
				continue
			}
			w8, w13 = 0, 2
			w15, w14 = w8, 2
			if f(g.top12r) >= c1_1 {
				lab = "598"
				continue
			}
			lab = pickS(s5 > 0.75, "44c", "598")
		case "598":
			if s2nd == 0 {
				g.st2ndV, s2nd = 1, 1
			}
			if w8&b2i(w13 == 2) != 0 {
				s3b := div(smax, s2nd)
				if f(s3b) >= c1_2 {
					lab = "664"
					continue
				}
				w14 = 1
				lab = pickS(w16i != 0, "6b0", "5e4")
				continue
			}
			if w15 == 0 || kcur != g.key1 || w13 != 2 {
				if w15 != 0 {
					w14 = 4
				}
				lab = "6ac"
				continue
			}
			w14 = 4
			s3b := div(smax, s2nd)
			if f(s3b) < c1_2 || !(f(g.top12r) < c1_1) {
				lab = pickS(w16i != 0, "6b0", "5e4")
				continue
			}
			lab = "688"
		case "664":
			if f(g.top12r) >= c1_1 {
				w14, lab = 1, "6ac"
				continue
			}
			lab = "688"
		case "688":
			w14 = 2
			g.preFinal = 2
			w0 += 2000
			g.preJudgeT = w0
			lab = pickS(w16i != 0, "6b0", "5e4")
		case "6ac":
			lab = pickS(w16i == 0, "5e4", "6b0")
		case "5e4":
			w16i = 1
			g.scoresTotal[0] = 1
			lab = pickS(w14 == 1, "6b8", "70c")
		case "6b0":
			lab = pickS(w14 == 1, "6b8", "70c")
		case "6b8":
			if w13 != 2 {
				lab = "70c"
				continue
			}
			s3b := div(smax, float32(w16i))
			w8 = 0
			if f(s3b) < c1_2 {
				lab = "7b4"
				continue
			}
			lab = pickS(f(g.top12r) < c1_55, "788", "7b4")
		case "70c":
			if w14 != 4 {
				w8, lab = 0, "7b4"
				continue
			}
			w8 = 1
			if kcur != g.key1 || w13 != 2 {
				lab = "7b4"
				continue
			}
			s3b := div(smax, float32(w16i))
			if !(f(s3b) >= c1_2) {
				lab = "7b4"
				continue
			}
			lab = pickS(f(g.top12r) >= c1_55, "7b4", "788")
		case "788":
			if rdp <= 3 || rdp > 4 || !(g.rT1all < 0.25) {
				lab = "7b4"
				continue
			}
			lab = "8c8"
		case "7b4":
			cond := func() bool {
				return sdiv(w17i, w16i) >= 3 && f(g.top12r) < c1_55 && rdp > 3 && rdp <= 5 && f(g.rT1all) < c0_26
			}
			if !(w14 != 1 || w12^1 != 0) && cond() {
				lab = "8c8"
				continue
			}
			if w8 != 0 && !(kcur != g.key1 || w12^1 != 0) && cond() {
				lab = "8c8"
				continue
			}
			lab = "8e0"
		case "8c8":
			w14 = 2
			g.preFinal = 2
			w0 += 3000
			g.preJudgeT = w0
			lab = "8e0"
		case "8e0":
			if s2nd == 0 {
				g.st2ndV, s2nd = 1, 1
			}
			if (w14 == 1 && w13 == 3) || (w14 == 4 && kcur == g.key1 && w13 == 3) {
				r := div(smax, s2nd)
				if r >= 1.5 && g.top13r < 4 && f(rdp) < c4_2 && f(g.top12r) < c1_7 {
					g.preFinal = 3
					g.preJudgeT = w0 + 4000
				}
			}
			return
		default:
			panic("key: judge step1 label " + lab)
		}
	}
}

func (g *judgeState) step2() int {
	t, c := g.top5, g.cnt5
	kcur := g.key1Current
	w15 := 0
	f := func(x float32) float64 { return float64(x) }
	if g.newAlgoSkip == 0 {
		g.fixFlg, g.judgeType = 0, 0
		key1 := g.key1
		g.finalKey = key1
		s1 := g.top12r
		d0 := f(s1)
		var lab string
		var w16, w14, w15f, w17 int
		switch {
		case d0 >= c1_8:
			w15, w16 = 0, 1
			g.fixFlg, g.judgeType = 1, 11
			lab = "44c"
		case g.scores[0] < g.scores[1] || g.scores5[0] < g.scores5[1] || g.tot[0] < g.tot[1] ||
			g.scores[0] < 5 || g.scores5[0] < 5 || g.tot[0] < 5:
			lab = "170"
		default:
			g.fixFlg, g.judgeType = 1, 21
			if g.minor1 == 1 {
				g.k1, g.k2 = -9, 11
			} else {
				g.k1, g.k2 = 21, 23
			}
			w15 = 0
			v := g.k1 + key1
			w17 = v
			if v > g.k2 {
				w17 = v - 12
			}
			g.keyChk = w17
			w16 = 1
			if w17 != kcur || d0 >= c1_39 {
				lab = "44c"
			} else {
				w15, w16 = 0, 22
				g.judgeType = 22
				g.finalKey = w17
				lab = "448"
			}
		}
	loop:
		for lab != "" {
			switch lab {
			case "170":
				if g.doshu12 == 1 {
					g.fixFlg = 1
					w16, w15f = 31, key1
					if d0 <= c1_2 && g.preFinal0 != 1 && g.preFinal0 != 4 {
						w15f, w16 = g.key2, 32
					}
					lab = "240"
					continue
				}
				w15 = 1
				if g.doshu13 != 1 {
					w16, lab = 0, "44c"
					continue
				}
				g.fixFlg, g.judgeType = 1, 41
				if g.key2-key1 != 5 || g.pCnt21 >= g.pCnt12 || g.rdp >= 2 {
					lab = "3c8"
					continue
				}
				w15 = 0
				g.finalKey = g.key2
				w16, lab = 42, "43c"
			case "240":
				g.finalKey = w15f
				g.judgeType = w16
				m := g.minor1
				if w15f == g.key2 {
					m = g.minor2
				}
				g.k1, g.k2 = 12, 24
				if m == 1 {
					g.k1 = -12
				}
				w17 = wrap24(g.k1 + w15f)
				g.keyChk = w17
				if w17 != kcur {
					lab = "444"
					continue
				}
				w15, w16 = 0, 1
				if s1 >= 1.25 || d0 >= c1_23 {
					lab = "44c"
					continue
				}
				rdp := g.rdp
				switch {
				case rdp >= 3.5:
					lab = "444"
				case d0 > c1_06 && rdp > 2.5 && rdp < 3:
					lab = "3b0"
				case d0 > c1_1 && rdp > 2 && rdp < 3:
					lab = "3b0"
				case d0 > c1_2 && rdp >= 3:
					lab = "3b0"
				default:
					w15, w16 = 0, 1
					lab = pickS(d0 > c1_06 || rdp >= 2, "44c", "3b0")
				}
			case "3b0":
				w15 = 0
				g.finalKey = w17
				w16, lab = 33, "43c"
			case "3c8":
				if g.stMax != 3 {
					break loop
				}
				r := div(g.stMaxV, g.st2ndV)
				if f(r) <= c1_4 || f(g.rT12all) >= c0_64 {
					lab = "444"
					continue
				}
				w15 = 0
				g.finalKey = g.key3
				w16, lab = 43, "43c"
			case "43c":
				g.judgeType = w16
				lab = "448"
			case "444":
				w15, lab = 0, "448"
			case "448":
				w16, lab = 1, "44c"
			case "44c":
				w14 = g.stMax
				if w16&1 == 0 && w14 == 1 && g.top23r >= 3 {
					g.fixFlg, g.finalKey, g.judgeType = 1, key1, 51
					break loop
				}
				if g.heiko12 == 1 && w15 != 0 {
					g.fixFlg, g.finalKey, g.judgeType = 1, key1, 61
					break loop
				}
				lab = "63c"
			case "63c":
				if g.heiko13 != 0 && w15 != 0 {
					g.fixFlg, g.finalKey, g.judgeType = 1, key1, 71
					if w14 == 2 && f(g.rKs21) > c1_1 {
						g.finalKey, g.judgeType = g.key2, 72
						break loop
					}
					lab = "820"
					continue
				}
				if w15 == 0 {
					break loop
				}
				if !(f(g.rKs12) < c0_6 || f(g.rT12all) < c0_64) {
					q := div(float32(c[0]), float32(c[4]))
					if f(q) > c8_4 && g.rdp < 2.5 {
						g.finalKey, g.fixFlg, g.judgeType = key1, 1, 781
						break loop
					}
				}
				sc, s5, tt := g.scores, g.scores5, g.tot
				if sc[1] <= sc[0] || s5[1] <= s5[0] || tt[1] <= tt[0] || sc[1] < sc[2] || s5[1] < s5[2] || tt[1] < tt[2] {
					lab = "914"
					continue
				}
				g.fixFlg, g.finalKey, g.judgeType = 1, g.key2, 82
				if f(g.rdp) >= c1_6 || d0 <= c1_2 || g.keyNo1 != 1 || g.rKs12 < 0.5 {
					if f(g.rdp) < c2_7 && d0 > c1_3 && f(g.rKs12) > c0_7 && g.rKs13 > 1 {
						g.finalKey, g.judgeType = key1, 84
					}
					break loop
				}
				g.finalKey, g.judgeType = key1, 83
				break loop
			case "820":
				if g.minor2 == 1 {
					g.k1, g.k2 = -9, 11
				} else {
					g.k1, g.k2 = 21, 23
				}
				v := g.k1 + g.key2
				w0 := v
				if v > g.k2 {
					w0 = v - 12
				}
				g.keyChk = w0
				if w0 == t[3] {
					if s1 >= 1.5 {
						break loop
					}
					if f(div(float32(c[0]), float32(c[3]))) >= c2_1 {
						break loop
					}
					g.finalKey, g.judgeType = g.key2, 73
					break loop
				}
				g.k1, g.k2 = 12, 24
				if g.minor2 == 1 {
					g.k1 = -12
				}
				w13 := wrap24(g.k1 + g.key2)
				g.keyChk = w13
				if w13 != t[3] || d0 >= c1_2 {
					break loop
				}
				if div(float32(c[0]), float32(c[3])) >= 2 {
					break loop
				}
				g.finalKey, g.judgeType = g.key2, 74
				break loop
			case "914":
				if g.st2ndV == 0 {
					g.st2ndV = 1
				}
				if g.key3 == kcur && w14 == 3 {
					r := div(g.stMaxV, g.st2ndV)
					if r > 1.25 && g.top13r < 2 && g.rdp < 6.5 {
						g.fixFlg, g.finalKey, g.judgeType = 1, g.key3, 93
						break loop
					}
				}
				g.fixFlg = 1
				g.judgeType = g.preJudgeT
				g.finalKey = key1
				switch g.preFinal {
				case 4:
					g.finalKey = kcur
				case 3:
					g.finalKey = g.key3
				case 2:
					g.finalKey = g.key2
				}
				break loop
			default:
				panic("key: judge step2 label " + lab)
			}
		}
	}
	c0, c4 := c[0], c[4]
	w11 := c0
	if c4 != 0 {
		w11 = sdiv(c0, c4)
	}
	if in3(kcur, t[:]...) {
		tt := g.tot
		if tt[3] > tt[0] && tt[3] > tt[1] && tt[3] > tt[2] && !(float64(g.rdp) > c3_8) &&
			!(float64(g.top12r) > c1_47) && !(w11 > 22) {
			if g.bpm < 121 || g.bpm > 128 {
				jt := g.judgeType
				if !(0 <= jt-51 && jt-51 <= 61 && (uint64(1)<<uint(jt-51))&0x2000000200000001 != 0) && jt != 31 {
					g.finalKey = kcur
				}
				return g.finalKey
			}
		}
	}
	switch g.judgeType {
	case 82:
		if g.rdp > 4 && w11 < 4 {
			g.finalKey = kcur
		}
	case 11:
		if float64(g.rdp) > c4_1 && (g.top12r <= 2 || g.top12r > 3) {
			g.finalKey = kcur
		}
	}
	return g.finalKey
}

func pick(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}

func pickS(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

func nz1(v int) int {
	if v == 0 {
		return 1
	}
	return v
}

func wrap24(v int) int {
	if v > 24 {
		return v - 12
	}
	return v
}
