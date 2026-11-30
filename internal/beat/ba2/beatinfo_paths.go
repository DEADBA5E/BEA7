package ba2

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

type Path1Result struct {
	Beats      []BeatInfo
	Bpm        float32
	Filtered   []BeatInfo
	FirstValid int
	HasRepIv   bool
	LastValid  int
	NA         int
	OK         bool
	RepIv      float32
	Seg        *BeatInfo
}

func eraseAt(L []BeatInfo, i int) []BeatInfo { return append(L[:i], L[i+1:]...) }

func bandvalOf(L []BeatInfo) map[int32]int32 {
	bv := map[int32]int32{}
	for _, b := range L {
		cat := b.C >> 8
		if bv[cat] == 0 {
			bv[cat] = b.C & 0xFF
		}
	}
	return bv
}

// ! 1011a0c94..1011a3ec8
func path1(L []BeatInfo, sr, total, w4, w5, w6 int) *Path1Result {
	res := &Path1Result{FirstValid: -1, LastValid: -1}
	defer func() { res.Filtered = L }()
	if len(L) == 0 {
		return res
	}

	R, ok := histRepInterval(L, 0, total)
	if !ok {
		return res
	}
	res.RepIv, res.HasRepIv = R, true

	lo, hi := tolBand(R)
	prev := float32(fp.Fminnm(float64(R)*0.04, 20.0))
	for i := 0; i < len(L); {
		p := prev
		cur := L[i].Iv
		prev = cur
		c2, ch := cur+cur, cur*0.5
		if inOpen(cur, lo, hi) || inOpen(c2, lo, hi) || inOpen(ch, lo, hi) {
			i++
			continue
		}
		plo, phi := tolBand(p)
		if inOpen(cur, plo, phi) || inOpen(c2, plo, phi) || inOpen(ch, plo, phi) {
			i++
			continue
		}
		L = eraseAt(L, i)
	}
	if len(L) == 0 {
		return res
	}

	a0 := L[0]
	a0.Iv = R
	A := []BeatInfo{a0}
	for k := 0; k < len(A); k++ {
		limit := total
		if k != len(A)-1 {
			limit = int(A[k+1].Pos) - int(A[k].Pos)
		}
		j := -1
		for ii, b := range L {
			if b.Pos == A[k].Pos {
				j = ii
				break
			}
		}
		if j >= 0 {
			if r2, ok := histRepInterval(L, j, limit); ok {
				A[k].Iv = r2
				A[k].F4 = 0
				A[k].C = 4

			}
		}
	}
	nA := len(A)
	res.NA = nA

	bandval := bandvalOf(L)
	if nA >= 1 {
		p := 1
		prevPos, prevC := L[0].Pos, L[0].C
		for kk := 0; kk < nA; kk++ {
			end := total
			if kk != nA-1 {
				end = int(A[kk+1].Pos)
			}
			tolN := fcvt(float64(float64(A[kk].Iv*float32(sr))) * 0.000125)
			for p < len(L) {
				cur := L[p]
				if int(cur.Pos) >= end {
					break
				}
				if absInt(int(prevPos)-int(cur.Pos)) < tolN {
					if bandval[prevC>>8] < bandval[cur.C>>8] {
						L = eraseAt(L, p-1)
						prevPos, prevC = L[p-1].Pos, L[p-1].C
					} else {
						L = eraseAt(L, p)
					}
				} else {
					prevPos, prevC = cur.Pos, cur.C
					p++
				}
			}
		}
	}

	segAdjust(A, L, total, sr)
	s := A[0]
	res.Seg = &s

	out, w27, l190, _ := generate(A, L, sr, total, w4, w5, w6)
	res.FirstValid, res.LastValid = w27, l190

	anchor := 0
	if w27 >= 0 {
		anchor = int(out[w27].Pos)
	}
	if len(out) == 0 {
		return res
	}
	out = gapCorrect4(out, total, w27, l190, sr)
	bpm := float32(60000.0) / out[0].Iv
	bpb := 4
	if w4 > 4 {
		bpb = w4
	}
	n := len(out)
	a := -1
	if n > 0 {
		a = lastLE(positions(out), anchor)
	}
	if n > 0 && a == -1 {
		a = 0
	}
	if n >= 1 {
		base := bpb + (cdiv(a, bpb)*bpb - a)
		for i2 := range out {
			out[i2].C = int32(cmodA(base+i2, bpb) + 1)
		}
	}
	res.Beats = inRange(out, total)
	res.Bpm = bpm
	res.OK = true
	return res
}

func inRange(out []BeatInfo, total int) []BeatInfo {
	r := out[:0]
	for _, b := range out {
		if 0 <= b.Pos && int(b.Pos) <= total {
			r = append(r, b)
		}
	}
	return r
}

type Path2Result struct {
	Beats []BeatInfo
	Bpm   float32
	OK    bool
	Segs  []BeatInfo
}

func bin400Raw(iv float32) int { return cdiv(fcvt(600000.0/float64(iv)+5.0), 10) }

func firstBin(L []BeatInfo, from int, bin int) int {
	for j := from; j < len(L); j++ {
		if bin400Raw(L[j].Iv) == bin {
			return j
		}
	}
	return -1
}

// ! 1011a3eec..1011a79f4
func path2(L []BeatInfo, infoL []BeatInfo, sr, total, w4, w5, w6 int) *Path2Result {
	res := &Path2Result{}
	if len(L) == 0 {
		return res
	}
	band := func(b BeatInfo) int { return int(b.C >> 8) }

	var bandIv []float32
	for _, b := range L {
		s := band(b)
		if s >= len(bandIv) {
			for len(bandIv) < s+1 {
				bandIv = append(bandIv, 0)
			}
			bandIv[s] = b.Iv
		} else if bandIv[pyIdx(s, len(bandIv))] == 0 {
			for j := s + 1; j < len(bandIv); j++ {
				if bandIv[pyIdx(j, len(bandIv))] != 0 {
					if near3(b.Iv, bandIv[pyIdx(j, len(bandIv))]) {
						bandIv[pyIdx(s, len(bandIv))] = b.Iv
					}
					break
				}
			}
		}
	}
	eraseBand := func(x int) {
		r := L[:0]
		for _, b := range L {
			if band(b) != x {
				r = append(r, b)
			}
		}
		L = r
	}

	nb := len(bandIv)
	i0 := 0
	for i0 < nb && bandIv[i0] == 0 {
		eraseBand(i0)
		i0++
	}
	if i0+1 < nb {

		st, ref, cnt, pref, pcnt := i0, bandIv[i0], 0, float32(0), 0
		i := i0 + 1
		for i < nb {
			v := bandIv[i]
			if v == 0 {
				eraseBand(i)
				i++
				continue
			}
			if near3(v, ref) {
				cnt++
				ref = v
				i++
				continue
			}
			if cnt > 1 && (cnt > 7 || !near3(v, pref)) {
				pref, pcnt, st, ref, cnt = ref, cnt, i, v, 0
				i++
				continue
			}
			for x := st; x < i; x++ {
				eraseBand(x)
			}
			st = max(st, i)
			if pcnt != 0 {
				ref, cnt = pref, pcnt
			} else {
				ref, cnt = bandIv[i], 0
			}
		}
		if pcnt != 0 && cnt <= 0 && st < i {
			for x := st; x < i; x++ {
				eraseBand(x)
			}
		}
	}

	if len(L) == 0 {
		return res
	}
	if len(L) > 1 {
		rs, cur, ref, cnt, pref, pcnt := 0, 1, L[0].Iv, 0, float32(0), 0
		for cur < len(L) {
			v := L[cur].Iv
			if near3(v, ref) {
				cur++
				cnt++
				ref = v
				continue
			}
			if cnt > 7 && (cnt > 31 || !near3(v, pref)) {
				rs = cur
				cur++
				pref, pcnt, cnt, ref = ref, cnt, 0, v
				continue
			}
			L = append(L[:rs], L[cur:]...)
			cur = rs
			if pcnt != 0 {
				ref, cnt = pref, pcnt
			} else {
				ref, cnt = L[rs].Iv, 0
			}
		}
		if pcnt != 0 && cnt <= 7 && rs != cur {
			L = L[:rs]
		}
	}

	n := len(L)
	var C []BeatInfo
	s12 := float32(0)
	for i := 0; i < n; {
		prev := s12
		var h [400]int
		if k0 := bin400Raw(L[i].Iv); 0 <= k0 && k0 < 400 {
			h[k0]++
		}
		for j := i + 1; j < n; j++ {
			if int(L[j].Pos)-int(L[i].Pos) > 8*sr {
				break
			}
			v := fcvt(600000.0/float64(L[j].Iv) + 5.0)
			if -9 <= v && v <= 3999 {
				h[cdiv(v, 10)]++
			}
		}
		kbin, bst := -1, 0
		for x := 0; x < 400; x++ {
			if h[x] > bst {
				bst, kbin = h[x], x
			}
		}
		if kbin == -1 {
			i++
			continue
		}
		if kbin == 0 {
			s12 = prev
		} else {
			s12 = float32(60000.0) / float32(kbin)
		}
		if near3(s12, prev) {
			i++
			continue
		}
		first := firstBin(L, i, kbin)
		best := first
		t := float32(fp.Fminnm(float64(s12)*0.04, 20.0))
		for _, c := range [3]float32{0.5 * s12, s12, s12 + s12} {
			bHi := fcvt(float64(float32(60000.0) / ((t + 0.5) + c)))
			bLo := fcvt(float64(float32(60000.0) / ((0.5 - t) + c)))
			if bHi < bLo && i < n {
				for bb := bHi; bb < bLo; bb++ {
					jb := firstBin(L, i, bb)
					if best > jb && jb != -1 {
						best = jb
					}
				}
			}
		}
		if best < 0 || first < 0 {
			i = best + 1
			continue
		}
		e := L[best]
		e.Iv = L[first].Iv
		C = append(C, e)
		i = best + 1
	}

	for c := 0; c < len(C); {
		m := len(C)
		win := total
		if c != m-1 {
			win = int(C[c+1].Pos) - int(C[c].Pos)
		}
		j := -1
		for q, b := range L {
			if b.Pos == C[c].Pos {
				j = q
				break
			}
		}
		if j < 0 {
			c++
			continue
		}
		r2, ok := histRepInterval(L, j, win)
		if !ok {
			c++
			continue
		}
		C[c].Iv, C[c].F4, C[c].C = r2, 0, 4
		if c >= 1 && near3(C[c].Iv, C[c-1].Iv) {
			C = eraseAt(C, c)
			c--
			continue
		}
		c++
	}

	bandval := bandvalOf(L)
	if len(L) > 0 {
		p := 1
		prevPos, prevC := L[0].Pos, L[0].C
		for cc := range C {
			endC := total
			if cc != len(C)-1 {
				endC = int(C[cc+1].Pos)
			}
			thr := fcvt(float64(float64(C[cc].Iv*float32(sr))) * 0.000125)
			for p < len(L) && int(L[p].Pos) < endC {
				if absInt(int(prevPos)-int(L[p].Pos)) >= thr {
					prevPos, prevC = L[p].Pos, L[p].C
					p++
				} else if bandval[prevC>>8] < bandval[L[p].C>>8] {
					L = eraseAt(L, p-1)
					prevPos, prevC = L[p-1].Pos, L[p-1].C
				} else {
					L = eraseAt(L, p)
				}
			}
		}
	}

	mC := len(C)
	if mC < 1 {
		return res
	}
	best := total
	if mC != 1 {
		best = int(C[1].Pos)
	}
	var s8 float32
	if best < 1 {
		best, s8 = 0, 0
	} else {
		s8 = float32(60000.0) / C[0].Iv
	}
	for ii := 1; ii < mC; ii++ {
		e := total
		if ii != mC-1 {
			e = int(C[ii+1].Pos)
		}
		if ln := e - int(C[ii].Pos); ln > best {
			best, s8 = ln, float32(60000.0)/C[ii].Iv
		}
	}
	res.Bpm = s8

	segAdjust(C, infoL, total, sr)
	res.Segs = append([]BeatInfo(nil), C...)
	out, _, _, segFirst := generate(C, L, sr, total, w4, w5, w6)

	out = gapCorrect2(out)
	M := 4
	if w4 > 4 {
		M = w4
	}
	if len(out) > 0 {
		kk := lastLE(positions(out), segFirst)
		if kk == -1 {
			kk = 0
		}
		r := cmodA(kk, M)
		for q := range out {
			out[q].C = int32(cmodA(M-r+q, M) + 1)
		}
	}
	res.Beats = inRange(out, total)
	res.OK = true
	return res
}

// ! Analyzer::getBpm @10118667c
func BpmX100(bpm float32) int32 { return fp.Fcvtzs32(float64(fp.FMA32(bpm, 100.0, 0.5))) }

type BABeat struct{ Bpm, NumBar, Pos int32 }

// ! BA_GetBeatList @1011aedc0
func BABeatList(beats []BeatInfo) []BABeat {
	out := make([]BABeat, len(beats))
	for i, b := range beats {
		out[i] = BABeat{Bpm: fp.Fcvtzs32(float64(float32(float32(6000000.0)/b.Iv) + 0.5)), NumBar: b.C, Pos: b.Pos}
	}
	return out
}

type Result struct {
	Beats    []BeatInfo
	Bpm      float32
	Decision *Decision
	Hendou   bool
	Judge    *bool

	Other   bool
	P1      *Path1Result
	P2      *Path2Result
	Written bool
}

// ! Analyzer::getBpm @10118667c
func (r Result) BpmX100() int32 { return BpmX100(r.Bpm) }

// ! BeatInfoAnalyzer::analyze @1011a0a34
func AnalyzeBeatInfo(raw []BeatInfo, sr, total int32, pdataLow []int16, nBands int32) Result {
	w4, w5, w6 := 4, 0, 0
	if nBands > 7 {
		w5 = int(nBands >> 1)
		w6 = int(nBands>>1) - 4
	}
	pristine := append([]BeatInfo(nil), raw...)
	infoL := append([]BeatInfo(nil), raw...)
	L2 := append([]BeatInfo(nil), raw...)
	p1 := path1(infoL, int(sr), int(total), w4, w5, w6)
	res := Result{P1: p1}
	if !p1.OK || p1.NA < 1 {
		return res
	}
	judge := judgeHendouDynamicPeak(pristine, int(sr), p1.Bpm, int(total), pdataLow)
	res.Judge = &judge
	p2 := path2(L2, p1.Filtered, int(sr), int(total), w4, w5, w6)
	res.P2 = p2
	if !p2.OK {
		return res
	}
	if !(abs32(p1.Bpm) > fltEps) || !(abs32(p2.Bpm) > fltEps) || len(p2.Beats) == 0 || sr == 0 {
		return res
	}
	d := decide(p2.Beats, p1.Bpm, p2.Bpm, int(sr), judge)
	res.Decision = d
	res.Other = d.Other
	res.Written = true
	if d.UsePath2 {
		res.Beats, res.Bpm, res.Hendou = p2.Beats, d.Bpm2, true
	} else {
		res.Beats, res.Bpm, res.Hendou = p1.Beats, d.Bpm1, false
	}
	return res
}
