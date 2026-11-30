package phrase

import (
	"slices"

	"github.com/cockroachdb/errors"
)

type judgeFront struct {
	alBars           []float64
	dur              float64
	genre, typ       int
	hhFlag           []uint8
	hp32             []float64
	hp32n8           int
	ieLevel          []float64
	llBars           []float64
	llFlag           []uint8
	midpeak          []float64
	mlBars           []float64
	mlFlag           []uint8
	mpBars           []float64
	secure           []int
	seg16k, seg8k    []int
	spBeat2, spBeats []int
	uta              []float64
}

func subMainDFront(D *features) *judgeFront {
	X := &judgeFront{}
	bp := D.BeatPos
	nb := D.NumBeats
	fs8, bpm := D.FS8, D.BPM
	if D.IntroFlag == 1 {
		ie := matrix{Cols: D.IntroEnd.Cols, Data: slices.Clone(D.IntroEnd.Data), Rows: D.IntroEnd.Rows}
		_, _, X.ieLevel = introEndFindB(&ie, D.IntroCols, D.IntroFirst, nb)
	}
	X.llBars, X.llFlag = lowlevelB(D.LowLevel, bp)
	X.mlFlag, X.mlBars = middlelevelB(D.MidLevel, bp)
	X.midpeak = slices.Clone(D.MidPeak)
	X.mpBars = middlepeakB(X.midpeak, nb, bp)
	X.alBars, _ = alllevelB(D.AllLevel, bp)
	X.hhFlag = hihatB(D.HiHat, bp)
	X.hp32, X.hp32n8 = highpeak32B(D.HighPeak32, bp)
	X.uta = utaumuA(&D.FFT1)
	_, comp2 := detectComp(D.LP16, D.AllPow16, D.RPHP, bp)
	fade := detectFadeout(D.LP16, D.AllPow16)
	mlr := calcMaxLevelRatio(D.Pow16b)
	b128a, b128b := detectBPM128(bpm)
	tenkei := detectTenkeiGenre1(bpm, D.Dotted)
	slowrock := detectSlowrock(D.RPHP, D.RP2HP)
	c1 := calcTrackLowPowerRatio(D.LP16, D.AllPow16, nb)
	c2 := calcTrackLowPowerRatio(D.LP16At40, D.AllPow16, nb)
	st758, _ := detectSlowTempo(fs8, bpm, c1.sums, D.SnarePos, D.Beats8, nb, D.SnareCount, D.SnareFirst)
	k3, k4, k5, k6 := detect4Kicks(D.RPHP, bpm, c1.sums)
	g := genreDevideOverall(c1.r, mlr, c1.m2, c2.m2, comp2, slowrock, st758, k4, k5, k6, k3, fade, b128a, b128b, tenkei)
	g = genre12FinalJudge(g, nb, D.LowPeak, D.LowPeak4)
	sp := findSecurePoint(D.LowPeak, bp)
	X.genre, X.secure = g, sp
	X.dur = float64(D.Total) / D.FS
	spb := make([]int, len(sp))
	if sp[0] != 0 {
		for i, v := range sp {
			spb[i] = (bp - 4) + v*4
		}
	}
	X.spBeats = spb
	sp2 := make([]int, len(spb))
	for i, v := range spb {
		if v >= 1 && v <= 199 {
			sp2[i] = v
		}
	}
	if sp[0] != 0 {
		var nz []int
		for _, v := range sp2 {
			if v != 0 {
				nz = append(nz, v)
			}
		}
		if len(nz) > 0 {
			sp2 = nz
		} else {
			sp2 = sp2[:1]
		}
	}
	X.spBeat2 = sp2
	switch {
	case g == 1:
		X.typ = 1
	case g != 2:
		X.typ = 2
	default:
		X.typ = 0
		if sp[0] != 0 {
			p8, k8 := secureSegments(sp, bp, 9, 36)
			p16, k16 := secureSegments(sp, bp, 17, 68)
			_, ba2, _ := blockAverage(p8, X.ieLevel, D.LowPeak, bp, D.LowPeak4)
			upSimpleloop(p8, k8, D.Band1, D.Band2, ba2)
			K16, _, _, _, _ := up4816(p16, k16, D.RP2HP)
			X.seg8k, X.seg16k = k8, K16
		}
	}
	return X
}

func glueAfterAdd(cand []int, D *features, X *judgeFront, s258 int) []int {
	lim1, lim2 := len(D.MidLevel), len(X.ieLevel)
	for len(cand) > 0 {
		if l := cand[len(cand)-1]; l <= lim1 && l <= lim2 {
			n := len(cand)
			for i := 0; i < n; i++ {
				if s258+3 < cand[i] {
					break
				}
				cand[i] = 0
			}
			for q := 0; q < n && len(cand) > 0; q++ {
				if cand[0] != 0 {
					break
				}
				cand = cand[1:]
			}
			break
		}
		cand = cand[:len(cand)-1]
	}
	return append([]int{s258}, cand...)
}

func judge(D *features) (r *Result, err error) {
	defer func() {
		if e := recover(); e != nil {
			r, err = nil, errors.Newf("phrase: Sub_Main_D: %v", e)
		}
	}()
	X := subMainDFront(D)
	bp := D.BeatPos
	s258 := D.BarPos
	g, typ := X.genre, X.typ
	if g == 2 {
		g, typ = typeGenreJudge(X.dur, D.LowPeak, bp, X.seg8k, X.seg16k, g)
	}
	X.genre, X.typ = g, typ
	ieOut, ie, flag760 := introEndJudgeMain(D.LowPeak, X.llBars, X.mpBars, bp, X.uta, X.spBeat2)
	A23 := anaData23(D.LowPeak, X.llBars, X.midpeak, X.mpBars, bp)
	var cand []int
	switch {
	case typ == 1:
		cand = subType1(D, X, A23, ieOut, ie, flag760, typ)
	case flag760 == 1:
		cand = judge23(A23, ieOut, ie, bp, typ)
		cand = addGenre23(D.LowLevel, X.midpeak, X.hp32, X.uta, X.ieLevel, cand, bp)
		cand = glueAfterAdd(cand, D, X, s258)
	default:
		cand = []int{0}
	}
	if typ != 1 {
		if flag760 == 0 {
			cand = []int{s258}
		}
		if len(cand) > 1 && cand[0] == cand[1] {
			cand = cand[1:]
		}
	}
	if g == 1 {
		return tail1(D, X, cand), nil
	}
	return tail23(D, X, cand, g), nil
}

func subType1(D *features, X *judgeFront, A23 [12][]float64, ieOut []int, ie, flag760, typ int) []int {
	bp := D.BeatPos
	s258 := D.BarPos
	if flag760 != 1 {
		if flag760 == 0 {
			return []int{s258}
		}
		return []int{0}
	}
	lp2 := D.LowPeak2
	n764, L := judgeLowpeak(ie, lp2, bp, X.llFlag)
	L920 := L[:n764]
	a := 0
	for k, v := range L920 {
		nxt := len(lp2)
		if k+1 < n764 {
			nxt = L920[k+1]
		}
		if nxt-v >= 113 {
			a = v
			break
		}
	}
	b, c, h := breakFind(n764, L, bp, X.llBars, X.mlBars, X.alBars)
	o := bigChangeFind(n764, L, bp, X.llBars, X.mlBars, X.alBars, X.ieLevel, D.LowPeak)
	var n784 int
	var L4e8 []int
	if a < 2 && b < 2 && o[0] < 2 {
		n784, L4e8 = 0, []int{ie}
	} else {
		n784, L4e8 = irregularJudge(ie, lp2, bp, a, b, c, o[0], o[1], o[2], o[3], X.llFlag, h)
	}
	sp := append([]int(nil), X.spBeats...)
	if len(sp) >= 1 && sp[0] >= 1 {
		for u := n784; u >= 0; u-- {
			for k := len(sp); k >= 1; k-- {
				av, bv := L4e8[u], sp[k-1]
				if av == bv {
					sp = append(sp[:k-1], sp[k:]...)
				} else if av+4 == bv || av-4 == bv {
					L4e8[u] = 0
					n784--
				}
			}
		}
		var t []int
		for _, v := range append(L4e8, sp...) {
			if v != 0 {
				t = append(t, v)
			}
		}
		L4e8 = sortDelete0(t)
		n784 = len(L4e8) - 1
	}
	L508 := judgeAll(n784, L4e8, bp, lp2, X.llFlag, X.mlFlag, X.hhFlag, D.LowPeak, X.llBars, X.mlBars, X.ieLevel, X.alBars)
	L528 := candidateAdjust(L508, X.alBars, X.llBars)
	var cand []int
	if float64(len(L528)) <= X.dur*0.052 {
		cand = append([]int(nil), L528...)
	} else {
		cand = rhythmPatternReject(L528, D.RPHP)
	}
	cand = append([]int{s258}, cand...)
	c940 := append([]int(nil), cand...)
	cand = judge23(A23, ieOut, ie, bp, typ)
	c960 := append([]int(nil), cand...)
	cand = addGenre1(A23[3], A23[4], A23[5], D.LowLevel, X.midpeak, X.hp32, c940, c960, bp)
	for i := range cand {
		if s258+3 < cand[i] {
			break
		}
		cand[i] = 0
	}
	for len(cand) > 0 && cand[0] == 0 {
		cand = cand[1:]
	}
	cand = append([]int{s258}, cand...)
	sp448 := X.spBeats
	for u := len(sp448); u >= 1; u-- {
		v := sp448[u-1]
		k := len(cand)
		for {
			if k < 1 || v == cand[k-1] {
				break
			}
			k--
			if !(v <= cand[k]) {
				cand = append(cand[:k+1], append([]int{v}, cand[k+1:]...)...)
				break
			}
		}
	}
	for u := len(sp448); u >= 1; u-- {
		av := sp448[u-1]
		for k := len(cand); k >= 2; k-- {
			bv := cand[k-1]
			if av-8 <= bv && bv <= av+8 && av != bv {
				cand = append(cand[:k-1], cand[k:]...)
			}
		}
	}
	if len(cand) > 1 && cand[0] == cand[1] {
		cand = cand[1:]
	}
	return cand
}

func newResult(D *features, mood, header1C, endBeat int, cand, fillPos []int, R dfcOut) *Result {
	r := &Result{BeatPos: D.BeatPos, EndBeat: endBeat, FirstMs: D.FirstMs, Header1C: header1C, Mood: mood,
		Phrases: make([]Phrase, len(cand))}
	if D.Key < 12 {
		r.Header1D = 1
	}
	for i := range r.Phrases {
		r.Phrases[i] = Phrase{Aori: R.aori[i], Beat: cand[i], Beat4: R.beat4[i], FillIn: R.fillIn[i], FillPos: fillPos[i],
			Judge: R.judge[i], Kind: R.kind[i], Moriage: R.moriage[i], Pos16: R.pos16[i], Pos4: R.pos4[i], Pos8: R.pos8[i]}
	}
	return r
}

func tail23(D *features, X *judgeFront, cand []int, g int) *Result {
	bp := D.BeatPos
	n := len(cand)
	Z := make([]int, n)
	zero := func() []int { return make([]int, n) }
	var codes, tk []int
	var B388 []float64
	yflag := 0
	if n == 1 {
		codes, tk = []int{10}, []int{10}
	} else {
		ab := abmelo(&D.FFT2, cand, bp, D.NumBeats)
		tk = hooksolo(X.mlBars, X.ieLevel, cand, X.uta, g)
		tk = tenkaimei(ab, tk)
		var A368 []float64
		A368, B388, _ = blockAverage(cand, X.ieLevel, D.LowPeak, bp, D.LowPeak4)
		codes, _ = songStructureJudge(cand, A368, B388)
		yflag, _ = yokuyo(X.ieLevel, cand)
	}
	_, outro := outroFeature(cand, codes, D.LowPeak, D.RP2HP, D.LowPeak4, bp)
	codes = append([]int(nil), tk...)
	featureLastAdjust(cand, codes, Z, outro, g, B388)
	R := dataFormatConvert(g, codes, zero(), zero(), zero(), zero(), zero())
	return newResult(D, g, yflag, outro[len(outro)-1], cand, Z, R)
}

func tail1(D *features, X *judgeFront, cand []int) *Result {
	bp := D.BeatPos
	n := len(cand)
	lowpeak, lp4 := D.LowPeak, D.LowPeak4
	Z := make([]int, n)
	A368, B388, C3a8 := blockAverage(cand, X.ieLevel, lowpeak, bp, lp4)
	codes, f788 := songStructureJudge(cand, A368, B388)
	yflag := 0
	if f788 != 1 {
		yflag = 1
	}
	introFeature(cand, codes, lowpeak, lp4, C3a8, Z, X.hp32, X.hp32n8)
	before := append([]int(nil), codes...)
	kind := append([]int(nil), codes...)
	_, outF := upSimpleloop(cand, kind, D.Band1, D.Band2, B388)
	K, o1, o2, o3, o4 := up4816(cand, kind, D.RP2HP)
	codes = K
	upsimpleloopB(cand, codes, before, outF)
	upFeature(cand, codes, lowpeak, C3a8, Z, X.hp32, X.hp32n8)
	hookFeature(cand, codes, lowpeak, lp4, C3a8, Z, X.hp32, X.hp32n8)
	codes, outro := outroFeature(cand, codes, lowpeak, D.RP2HP, lp4, bp)
	fill := make([]int, n)
	fillAdjust(cand, codes, Z, lowpeak, D.AllPow16, fill)
	featureLastAdjust(cand, codes, Z, outro, 1, B388)
	R := dataFormatConvert(1, codes, o2, o3, o4, o1, fill)
	return newResult(D, 1, yflag, outro[len(outro)-1], cand, Z, R)
}
