package phrase

import (
	"slices"
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const k1e4 = 1e-4

func beatsSamplesCalc(n int, fs, bpm float64, firstms int) ([]int, int) {
	per := float64(fs*60.0) / bpm
	off := cvt(fp.FMA(float64(fs*0.001), float64(firstms), 0.5))
	nb := cvt(float64(n-off) / per)
	b0 := float64(off) + 1.5
	if nb < 0 {
		return nil, nb
	}
	beats := make([]int, nb)
	for k := range beats {
		beats[k] = cvt(fp.FMA(per, float64(k), b0))
	}
	if nb >= 1 && beats[nb-1] > n {
		beats[nb-1] = n
	}
	return beats, nb
}

type rhythmState struct {
	gmax  float64
	last  float64
	lp    rpLP200
	lp10  cfilter
	shift int
}

func rhythmPattern(st *rhythmState, x []float64, bpm, fs float64, firstms, bar0, mode int) (bool, []uint8) {
	n := len(x)
	perf := float64(fs*60.0)/bpm + 0.5
	P := cvt(perf)
	if P == 0 {
		return false, nil
	}
	off := cvt(fp.FMA(float64(float64(firstms)*0.001), fs, 0.5))
	s := (bar0-1)*P + off
	nbeats := sdiv(n-s, P)
	nb4 := sdiv(nbeats, 4)
	d8in := k1e4
	if mode >= 2 {
		d8in = st.gmax
	}
	savedShift := st.shift
	var y []float64
	if st.lp.kind == 0 {
		y = make([]float64, n)
	} else {
		fl := make([]*cfilter, len(st.lp.f))
		for i := range st.lp.f {
			fl[i] = &st.lp.f[i]
		}
		y = run2(x, fl...)
	}
	absInPlace(y)
	st.lp10.filter2(y, y)
	Pf := float64(int64(perf))
	P4f := Pf * 4.0
	P4 := cvt(P4f)
	nbars := nb4
	if nb4*P4+s > n {
		nbars--
	}
	if nbars <= 0 {
		st.last = y[n-1]
		st.shift = savedShift
		st.gmax = d8in
		return true, make([]uint8, 1)
	}
	out := make([]uint8, nbars*16)
	q := cvt(float64(Pf*0.25) + 0.5)
	s1 := s + 1
	shift := 0
	if nbars >= 2 {
		shift = rhythmPhase(y, n, s, s1, P, Pf, P4, P4f, q, nbars)
	}
	end := nbeats*P + s
	st.shift = shift
	sh := shift
	if mode > 1 {
		sh = savedShift
	}
	for i := n - 1; i >= 1; i-- {
		y[i] = y[i] - y[i-1]
	}
	y[0] = y[0] - st.last
	w24 := end - s1
	if s1 > sh && end-sh <= n {
		lo := s1 - 1 - sh
		y = append([]float64(nil), sl(y, lo, lo+w24+1)...)
	} else if end-sh-1 <= n && s1 < sh {
		w2 := end - sh - 1
		tmp := append([]float64(nil), sl(y, 0, w2)...)
		if n < w24 {
			y = append(y, make([]float64, w24-n)...)
		}
		for i := 0; i < sh-s && i < len(y); i++ {
			y[i] = 0
		}
		for i, v := range tmp {
			if sh-s+i < len(y) {
				y[sh-s+i] = v
			}
		}
	}
	gmax := k1e4
	prev := 0.0
	offs := [4]float64{0, float64(Pf * 0.25), float64(Pf * 0.5), float64(Pf * 0.75)}
	bases := [4]float64{0, Pf, Pf + Pf, float64(Pf * 3.0)}
	var vals [16]float64
	for b := 0; b < nbars; b++ {
		st0 := fp.FMA(P4f, float64(b), 1.0)
		k := 0
		for _, bb := range bases {
			sb := st0
			if bb != 0 {
				sb = st0 + bb
			}
			for _, o := range offs {
				v := sb
				if o != 0 {
					v = sb + o
				}
				i0 := cvt(v)
				vals[k] = lastMax(sl(y, i0-1, i0-1+q))
				k++
			}
		}
		thr1 := float64(gmax * 0.178)
		barmax := prev
		for it := 0; it < 6; it++ {
			m := vals[0]
			kk := 0
			for i := 1; i < 16; i++ {
				if m < vals[i] {
					kk = i
				}
				m = fp.Fmaxnm(m, vals[i])
			}
			if it == 0 {
				barmax = m
			}
			if m > k1e4 && m > float64(barmax*0.596) && m > thr1 {
				out[b*16+kk] = 1
				vals[kk] = 0
			}
		}
		prev = barmax
		gmax = fp.Fmaxnm(gmax, prev)
	}
	st.gmax = gmax
	return true, out
}

func rhythmPhase(y []float64, n, s, s1, P int, Pf float64, P4 int, P4f float64, q, nbars int) int {
	L := (nbars - 1) * P4
	z := make([]float64, L)
	copy(z, sl(y, s+P4, s+P4+L))
	var idx [8]int
	inv := 1.0 / Pf
	lim := cvt(float64(Pf * 0.0625))
	n5 := 5 * P
	cnt0 := sdiv(n5, 4)
	w24 := 0
	d12 := 0.0
	s40 := 0
	for k := 0; k < 8; k++ {
		if k != 0 {
			if j := idx[k-1]; j <= L && j >= 1 {
				z[j-1] = 0
			}
		}
		mx := 0.0
		idx[k] = 0
		if L > 0 {
			ik := argmax(z)
			mx, idx[k] = z[ik], ik+1
		}
		t := 0xFFFF
		if P4f != 0 {
			t = cvt(float64(float64(float64(idx[k])*0.25) * inv))
		}
		m := P4*t + P4
		e := m + s
		ee := e
		if n < ee {
			ee = n
		}
		v := y[ee-1]
		if !(v > float64(mx*0.2)) {
			continue
		}
		if !(m < L-P4) {
			continue
		}
		link := sl(y, s-1+m, s+m+P4)
		y0, y1 := y[e], y[e+1]
		found, ok := 0, false
		if v > y0 {
			if !(y0 > y1) || !(y1 > y[e+2]) {
				continue
			}
			for i := 0; i < q; i++ {
				if y[e-i-3]-y[e-i-2] < 0 {
					found, ok = ^i, true
					break
				}
			}
		} else {
			if y0 > y1 || y1 > y[e+2] {
				continue
			}
			for i := 0; i < q; i++ {
				if y[e+1+i]-y[e+i] < 0 {
					found, ok = i+1, true
					break
				}
			}
		}
		if ok {
			w24 = found + m
			d12 = y[s-1+w24]
		}
		if !(d12 > float64(mx*0.595662)) {
			continue
		}
		mn := minVal(link)
		if n5 < 4 {
			continue
		}
		flag, cnt, thr, rel := false, 0, float64((mn+mx)*0.5), -1
		w11, w12, cur := s-2, s-3, mx
		done := false
		for it := 0; it < cnt0; it++ {
			if flag {
				if y[w24+w11] > float64(cur*1.12) {
					cnt, flag = 0, false
				} else {
					cnt++
					if cnt >= lim {
						done = true
						break
					}
					flag = true
				}
			} else {
				a2, a1 := y[w24+w12], y[w24+w11]
				if a2 >= a1 && a1 < thr {
					s40, flag, cur = w24+rel, true, a1
				} else {
					flag = false
				}
			}
			w12--
			w11--
			rel--
		}
		if !done {
			continue
		}
		if cur == 0 {
			return 0
		}
		if !(d12 > float64(cur*2.11)) {
			continue
		}
		w8 := cvt(float64(m) + 0.5 - float64(s40))
		if s1 < w8 {
			return s1
		}
		return w8
	}
	return 0
}

func sdivFloor8(w int) int {
	if w < 0 {
		w += 7
	}
	return w >> 3
}

var refDotted = [16]uint8{1, 0, 0, 0, 0, 0, 1}

func beatpos2016Dotted(pat []uint8, nb int) int {
	if nb < 16 || cvt(float64(float64(len(pat))*0.03125)) < 2 {
		return 0
	}
	n := 16 * sdiv(nb, 8)
	if n < 1 {
		n = 1
	}
	for t := 0; t < n; t++ {
		if t+16 <= len(pat) && eq16(pat[t:t+16], refDotted) {
			return 1
		}
	}
	return 0
}

func barPositionJudge(x30 []float64, bpm, fs float64, firstms int) int {
	n := len(x30)
	t := 0.5
	if bpm != 0 {
		t = 60.0 / bpm
	}
	P := cvt(fp.FMA(t, fs, 0.5))
	v := 0.0
	if n >= 2 {
		off := cvt(fp.FMA(float64(float64(firstms)*0.001), fs, 0.5))
		for i := 0; i < n-1; i++ {
			if off+i >= n {
				continue
			}
			a := x30[off+i]
			if a < 0 {
				a = -a
			}
			if a > 0.0005 {
				v = float64(i + 1)
				break
			}
		}
	}
	var r float64
	if P == 0 {
		r = float64(v * dbits(0x3F37C6F8C751F177))
	} else {
		r = v / float64(P)
	}
	return cvt(r+0.5) + 1
}

func lowPower16(f *cfilter, x []float64, bpm, fs float64, beats []int, nb int) ([]float64, []float64) {
	y := make([]float64, len(x))
	f.filter2(x, y)
	per := float64(fs*60.0) / bpm
	q := cvt(fp.FMA(per, 0.25, 0.5))
	pm1 := cvt(per+0.5) - 1
	if nb < 0 {
		nb = 0
	}
	out := make([]float64, 4*nb)
	for k := 0; k < nb; k++ {
		b := beats[k]
		e := pm1 + b
		if k+2 < nb {
			e = beats[k+1]
		}
		out[4*k] = sqsum8(sl(y, b-1, b-1+q))
		b2 := b + q
		out[4*k+1] = sqsum8(sl(y, b2-1, b2-1+q))
		b3 := b2 + q
		out[4*k+2] = sqsum8(sl(y, b3-1, b3-1+q))
		w9 := b3 + q
		if e-w9 > 0 {
			out[4*k+3] = sqsum8(sl(y, w9-1, w9-1+(e-w9)))
		}
	}
	if !(5512.45 < fs && fs < 5512.55) {
		for i := range out {
			out[i] = out[i] * 4.0
		}
	}
	nb4 := sdiv(nb, 4)
	bars := make([]float64, max(nb4, 0))
	if nb >= 4 {
		for j := 0; j < nb4; j++ {
			s := 0.0
			for _, v := range out[16*j : 16*j+16] {
				s = s + v
			}
			bars[j] = s
		}
	}
	return out, bars
}

func sortDescendIdx(v []float64) ([]float64, []int) {
	o := make([]int, len(v))
	for i := range o {
		o[i] = i
	}
	sort.SliceStable(o, func(a, b int) bool { return -v[o[a]] < -v[o[b]] })
	sv := make([]float64, len(v))
	for i, k := range o {
		sv[i] = v[k]
		o[i] = k + 1
	}
	return sv, o
}

type snareBar struct {
	I []int
	v []float64
}

func snareFilter(c *consts, x []float64) []float64 {
	a, b, a2, b2, lp := c.snA, c.snB, c.snA, c.snB, c.snLP
	y := run2(x, &a, &b, &a2, &b2)
	absInPlace(y)
	lp.filter1(y, y)
	for i := len(y) - 1; i >= 1; i-- {
		y[i] = y[i] - y[i-1]
	}
	if len(y) > 0 {
		y[0] = 0
	}
	return y
}

func snarePositions(env []float64, beats []int, nb int) []snareBar {
	var bars []snareBar
	if nb >= 8 {
		for g := 0; g < sdivFloor8(nb); g++ {
			b0, b1 := beats[4*g], beats[4*g+4]
			v, I := sortDescendIdx(sl(env, b0-1, b0-1+(b1-b0)))
			bars = append(bars, snareBar{I: I, v: v})
		}
	}
	return bars
}

func snareForGenre(fs, bpm float64, firstms int, beats []int, nb, fourKicks int, pat []uint8, bars []snareBar) ([]int, int, int) {
	nb8 := nb &^ 7
	if nb < 0 {
		nb8 = (nb + 7) &^ 7
	}
	if nb8 < 0 {
		nb8 = 0
	}
	pos := make([]int, nb8)
	bpm_, fs_ := bpm, fs
	if bpm == 0 {
		bpm_ = 120
	}
	if fs == 0 {
		fs_ = 5512.5
	}
	per := float64(fs_*60.0) / bpm_
	q := cvt(fp.FMA(per, 0.25, 0.5))
	if nb >= 8 {
		tol := q - 20
		cnt := 0
		for g := 0; g < sdivFloor8(nb); g++ {
			v, I := bars[g].v, bars[g].I
			L := len(v)
			if L < 2 {
				continue
			}
			b0 := beats[4*g]
			i := 0
			for i != L-1 {
				if cnt >= 1 {
					a := I[i] + b0
					hit := false
					for j := 0; j < cnt; j++ {
						if pos[j]-tol <= a && a <= pos[j]+tol {
							hit = true
							break
						}
					}
					if hit {
						i++
						continue
					}
				}
				if cnt >= nb8 {
					i++
					continue
				}
				if float64(v[i]*0.9886) > v[i+1] {
					pos[cnt] = b0 - 1 + I[i]
					cnt++
					i++
					continue
				}
				if i+3 > L {
					break
				}
				if float64(v[i+1]*0.9886) > v[i+2] {
					i++
					continue
				}
				break
			}
		}
	}
	slices.Sort(pos)
	opos := slices.Clone(pos)
	if nb >= 8 {
		W10 := cvt((per + per) + 0.5)
		W11 := cvt(float64(per*4.0) + 0.5)
		W13 := cvt(float64(per*0.125) + 0.5)
		W12 := cvt(fp.FMA(float64(fs_*0.001), float64(firstms), 0.5))
		w8 := nb8
		if w8 < 1 {
			w8 = 1
		}
		for k := 0; k < w8; k++ {
			pv := pos[k]
			if pv == 0 {
				continue
			}
			fa := false
			for j := 0; j < w8; j++ {
				u := pos[j]
				if u == 0 {
					continue
				}
				if (u-W13 <= pv-W10 && pv-W10 <= u+W13) || (u-W13 <= pv+W10 && pv+W10 <= u+W13) {
					fa = true
					break
				}
			}
			fb := false
			for j := 0; j < w8; j++ {
				u := pos[j]
				if u == 0 {
					continue
				}
				if (u-q <= pv-W11 && pv-W11 <= u+W13) || (u-q <= pv+W11 && pv+W11 <= u+W13) {
					fb = true
					break
				}
			}
			if !fa {
				pos[k] = 0
				if !fb {
					opos[k] = 0
				}
				continue
			}
			s := sdiv(pv-W12, q)
			if s-6 < 0 || s+5 >= len(pat) {
				continue
			}
			p1 := pat[s-4] == 1
			neigh := (p1 && pat[s+2] == 1) || (pat[s-6] == 1 && pat[s+5] == 1) || (p1 && pat[s+4] == 1)
			if !neigh || pat[s] == 1 {
				pos[k] = 0
			}
		}
		if fourKicks != 1 {
			for k := 0; k < w8; k++ {
				u := opos[k]
				if u == 0 {
					continue
				}
				s := sdiv(u+^W12, q)
				if s >= 0 && s+1 < len(pat) && pat[s] == 1 {
					opos[k] = 0
				}
			}
		}
	}
	slices.Sort(opos)
	x11 := 0
	if nb > 7 {
		w11 := nb8
		if w11 < 1 {
			w11 = 1
		}
		x11 = w11
		for k := 0; k < w11; k++ {
			if opos[k] != 0 {
				x11 = k
				break
			}
		}
	}
	c190 := nb8 - x11
	c194 := x11 + 1
	if nb8-c194 >= 0 {
		off := cvt(fp.FMA(float64(fs_*0.001), float64(firstms), 0.5))
		for k := c194 - 1; k < nb8; k++ {
			opos[k] -= off
		}
	}
	return opos, c190, c194
}

type stageBOut struct {
	barPos, dotted, snareCount, snareFirst int
	snarePos                               []int
}

func subMainB(c *consts, buf []float64, bpm float64, firstms int) stageBOut {
	fs8 := c.fs8
	n := len(buf)
	x := buf[:min(cvt(float64(fs8*210.0)), n)]
	beats, nb := beatsSamplesCalc(len(x), fs8, bpm, firstms)
	rs := rhythmState{gmax: k1e4, lp: cloneLP(c.bLP200), lp10: c.bLP10}
	_, pat := rhythmPattern(&rs, x, bpm, fs8, firstms, 1, 1)
	f100 := c.bLP100
	_, barE := lowPower16(&f100, buf, bpm, fs8, beats, nb)
	fk, _, _, _ := detect4Kicks(pat, bpm, barE)
	env := snareFilter(c, x)
	bars := snarePositions(env, beats, nb)
	pos, count, first := snareForGenre(fs8, bpm, firstms, beats, nb, fk, pat, bars)
	return stageBOut{barPos: barPositionJudge(buf[:min(cvt(float64(fs8*30.0)), n)], bpm, fs8, firstms),
		dotted: beatpos2016Dotted(pat, nb), snareCount: count, snareFirst: first, snarePos: pos}
}

func cloneLP(l rpLP200) rpLP200 {
	return rpLP200{f: slices.Clone(l.f), kind: l.kind}
}
