package phrase

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

type rpHP struct {
	gmax  float64
	last  float64
	lp    rpLP200
	lp10  cfilter
	shift int
}

type rp2HP struct {
	gmax  float64
	hp    [4]cfilter
	last  float64
	lp    rpLP200
	lp10  cfilter
	lp10b cfilter
	shift int
}

func filtLP(l *rpLP200, x []float64) []float64 {
	if l.kind == 0 {
		return make([]float64, len(x))
	}
	fl := make([]*cfilter, len(l.f))
	for i := range l.f {
		fl[i] = &l.f[i]
	}
	return run2(x, fl...)
}

func rpPhase(y []float64, n, s, P4, q int, per float64, nbars int, falling bool) int {
	L := (nbars - 1) * P4
	z := make([]float64, max(L, 0))
	copy(z, sl(y, s+P4-1, s+P4-1+L))
	var idx [8]int
	inv := 1.0 / per
	w28, lim := cvt(float64(per*1.25)), cvt(float64(per*0.0625))
	d15, s28, sp10 := 0.0, 0, 0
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
		if float64(per*4.0) != 0 {
			t = cvt(float64(float64(float64(idx[k])*0.25) * inv))
		}
		m := t*P4 + P4
		e := m + s - 1
		v := y[min(e, n)-1]
		if !(v > float64(mx*0.2)) {
			continue
		}
		if !(m < L-P4) {
			continue
		}
		link := sl(y, s-2+m, s-2+m+P4+1)
		y0, y1 := y[e], y[e+1]
		found, ok := 0, false
		if v > y0 {
			if !falling {
				continue
			}
			if !(y0 > y1) || !(y1 > y[e+2]) {
				continue
			}
			for i := 0; i < q; i++ {
				if y[e-3-i]-y[e-2-i] < 0 {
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
			sp10 = found + m
			d15 = y[s-2+sp10]
		}
		if !(d15 > float64(mx*0.595662)) {
			continue
		}
		mn := minVal(link)
		if w28 < 1 {
			continue
		}
		thr := float64((mn + mx) * 0.5)
		flag, cntv, w8, cur, done := false, 0, sp10-1, mx, false
		for it := 0; it < w28; it++ {
			if flag {
				if y[s+w8-2] > float64(cur*1.12) {
					cntv, flag = 0, false
				} else {
					cntv++
					if cntv >= lim {
						done = true
						break
					}
					flag = true
				}
			} else {
				a2, a1 := y[s+w8-3], y[s+w8-2]
				if a2 >= a1 && a1 < thr {
					flag, s28, cur = true, w8, a1
				} else {
					flag = false
				}
			}
			w8--
		}
		if !done {
			continue
		}
		if cur == 0 {
			return 0
		}
		if !(d15/cur > 2.11) {
			continue
		}
		w := cvt(float64(m) + 0.5 - float64(s28))
		if w < s {
			return w
		}
		return s
	}
	return 0
}

func shiftEnv(y []float64, n, s, sh, eL int) []float64 {
	if sh < s {
		if eL-sh <= n {
			lo := s - sh - 1
			return append([]float64(nil), sl(y, lo, lo+(eL-s)+1)...)
		}
		return y
	}
	w2 := eL - sh - 1
	if w2 <= n && sh > s {
		tmp := append([]float64(nil), sl(y, 0, w2)...)
		if n < eL-s {
			y = append(append([]float64(nil), y...), make([]float64, eL-s-n)...)
		}
		o := sh - s + 1
		for i := 0; i < o && i < len(y); i++ {
			y[i] = 0
		}
		for i, v := range tmp {
			if o+i < len(y) {
				y[o+i] = v
			}
		}
	}
	return y
}

func pick16(vals *[16]float64, gmax float64, out []uint8, base, iters int, ratio float64) float64 {
	thr1 := float64(gmax * 0.178)
	barmax := 0.0
	for it := 0; it < iters; it++ {
		m, k := vals[0], 0
		for i := 1; i < 16; i++ {
			if m < vals[i] {
				k = i
			}
			if !(m >= vals[i]) {
				m = vals[i]
			}
		}
		if it == 0 {
			barmax = m
		}
		if m > 1e-4 && m > float64(barmax*ratio) && m > thr1 {
			out[base+k] = 1
			vals[k] = 0
		}
	}
	return barmax
}

func rpBars(y []float64, beats []int, b90, s int, per float64, nbars, q int, gmax float64, out []uint8, iters int, ratio float64) float64 {
	n, nba := len(y), len(beats)
	offs := [3]float64{float64(per * 0.25), float64(per * 0.5), float64(per * 0.75)}
	var vals [16]float64
	for bar := 0; bar < nbars; bar++ {
		w21 := b90 + 4*bar
		k := 0
		for j := 0; j < 4; j++ {
			if w21+j > nba {
				return gmax
			}
			d8 := float64(beats[w21+j-1]-s) + 0.5
			for o := -1; o < 3; o++ {
				v := d8
				if o >= 0 {
					v = d8 + offs[o]
				}
				w8 := cvt(v)
				if w8+q > n {
					return gmax
				}
				vals[k] = lastMax(sl(y, w8, w8+q))
				k++
			}
		}
		bm := pick16(&vals, gmax, out, 16*bar, iters, ratio)
		if !(gmax >= bm) {
			gmax = bm
		}
	}
	return gmax
}

func rpGeom(x []float64, firstms, b90 int, beats []int, cnt int, bpm, fs float64) (n int, per float64, eL, s, P4, nbars int) {
	n = len(x)
	per = float64(fs*60.0) / bpm
	eL = beats[cnt-1] + cvt(per) - 1
	if eL > n {
		eL = beats[cnt-1]
	}
	nb4 := sdiv(cnt-b90+1, 4)
	off := cvt(fp.FMA(float64(float64(firstms)*0.001), fs, 0.5))
	s = cvt(fp.FMA(per, float64(b90-1), float64(off+1)))
	P4 = cvt(float64(per * 4.0))
	nbars = nb4
	if nb4*P4+(s-1) > n {
		nbars--
	}
	return
}

func diffLast(y []float64, last float64) {
	for i := len(y) - 1; i >= 1; i-- {
		y[i] = y[i] - y[i-1]
	}
	y[0] = y[0] - last
}

func rhythmHP(r *rpHP, x []float64, firstms, b90, b78 int, beats []int, cnt int, bpm, fs float64) []uint8 {
	n, per, eL, s, P4, nbars := rpGeom(x, firstms, b90, beats, cnt, bpm, fs)
	gmax := k1e4
	if b78 > 1 {
		gmax = r.gmax
	}
	y := filtLP(&r.lp, x)
	absInPlace(y)
	r.lp10.filter2(y, y)
	old := r.shift
	if nbars <= 0 {
		r.last, r.gmax = y[n-1], gmax
		return make([]uint8, 1)
	}
	out := make([]uint8, 16*nbars)
	q := cvt(float64(per * 0.25))
	shift := 0
	if nbars >= 2 {
		shift = rpPhase(y, n, s, P4, q, per, nbars, true)
	}
	r.shift = shift
	sh := shift
	if b78 > 1 {
		sh = old
	}
	lastNew := y[n-1]
	diffLast(y, r.last)
	r.last = lastNew
	y = shiftEnv(y, n, s, sh, eL)
	r.gmax = rpBars(y, beats, b90, s, per, nbars, q, gmax, out, 6, 0.596)
	return out
}

func rhythm2HP(r *rp2HP, x []float64, firstms, b90, b78 int, beats []int, cnt int, bpm, fs float64) []uint8 {
	n, per, eL, s, P4, nbars := rpGeom(x, firstms, b90, beats, cnt, bpm, fs)
	gmax := k1e4
	if b78 > 1 {
		gmax = r.gmax
	}
	old := r.shift
	y := filtLP(&r.lp, x)
	env := append([]float64(nil), y...)
	absInPlace(env)
	r.lp10.filter2(env, env)
	if nbars <= 0 {
		r.last, r.gmax, r.shift = env[n-1], gmax, old
		return make([]uint8, 1)
	}
	out := make([]uint8, 16*nbars)
	q := cvt(float64(per * 0.25))
	shift := 0
	if nbars >= 2 {
		shift = rpPhase(env, n, s, P4, q, per, nbars, false)
	}
	r.shift = shift
	sh := shift
	if b78 > 1 {
		sh = old
	}
	for i := range r.hp {
		r.hp[i].filter2(y, y)
	}
	e2 := append([]float64(nil), y...)
	absInPlace(e2)
	r.lp10b.filter2(e2, e2)
	lastNew := e2[n-1]
	diffLast(e2, r.last)
	r.last = lastNew
	e2 = shiftEnv(e2, n, s, sh, eL)
	r.gmax = rpBars(e2, beats, b90, s, per, nbars, q, gmax, out, 12, 0.5)
	return out
}
