package phrase

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

func perInt(fs, bpm float64) int { return cvt(float64(fs*60.0) / bpm) }

func envChain(x []float64, f1 *cfilter, f2 ...*cfilter) []float64 {
	y := run2(x, f2...)
	absInPlace(y)
	if f1 != nil {
		f1.filter1(y, y)
	}
	return y
}

func clampedEnd(beats []int, cnt, per, n int) int {
	e := beats[cnt-1] + per
	if e-1 <= n {
		return e
	}
	return n
}

func perBeat(y []float64, bb []int, cnt int, f func([]float64) float64) []float64 {
	n := len(y)
	out := make([]float64, cnt)
	for k := 0; k < cnt; k++ {
		b, e := bb[k], bb[k+1]
		if 0 < b && b <= n && e-1 <= n {
			out[k] = f(sl(y, b-1, e-1))
		}
	}
	return out
}

func fullBeats(beats []int, cnt, per, n int) []int {
	return append(append([]int(nil), beats...), clampedEnd(beats, cnt, per, n))
}

func lowPeak(f100, f5 *cfilter, x []float64, beats []int, cnt int, bpm, fs, prev float64) ([]float64, []float64, []float64) {
	y := envChain(x, f5, f100)
	n := len(y)
	bb := append(append([]int(nil), beats[:cnt]...), beats[cnt-1]+perInt(fs, bpm))
	lp := make([]float64, cnt)
	for k := 0; k < cnt; k++ {
		b, e := bb[k], bb[k+1]
		if 0 < b && b <= n && e-1 <= n {
			lp[k] = lastMax(sl(y, b-1, e-1))
		}
	}
	lp4 := make([]float64, 4*cnt)
	for k := 0; k < cnt; k++ {
		b, e := bb[k], bb[k+1]
		q := cvt(fp.FMA(float64(e-b), 0.25, 0.5))
		u4, u1, u2 := b+q, b+2*q, b+3*q
		if 0 < b && b <= n && u4-1 <= n {
			lp4[4*k] = lastMax(sl(y, b-1, b-1+q))
		}
		if 0 < u4 && u4 <= n && u1-1 <= n {
			lp4[4*k+1] = lastMax(sl(y, u4-1, u1-1))
		}
		if 0 < u1 && u1 <= n && u2-1 <= n {
			lp4[4*k+2] = lastMax(sl(y, u1-1, u2-1))
		}
		if 0 < u2 && u2 <= n && e-1 <= n {
			lp4[4*k+3] = lastMax(sl(y, u2-1, e-1))
		}
	}
	fl := make([]float64, cnt)
	if cnt >= 1 && prev != 0 {
		v := lp[0]
		if v <= prev {
			if v < prev && v+v < prev {
				fl[0] = 0.5
			}
		} else if float64(prev*1.77) < v {
			fl[0] = 1.0
		}
		if v <= 0.09 && prev <= 0.09 {
			fl[0] = float64(fl[0] * 0.8)
		}
	}
	for k := 1; k < cnt; k++ {
		a, b := lp[k-1], lp[k]
		if b <= a {
			if b < a && a > b+b {
				fl[k] = 0.5
			}
		} else if float64(a*1.77) < b {
			fl[k] = 1.0
		}
		if b <= 0.09 && a <= 0.09 {
			fl[k] = float64(fl[k] * 0.8)
		}
	}
	return lp, lp4, fl
}

func lowLevel(f150, f5 *cfilter, x []float64, beats []int, cnt int, bpm, fs float64) []float64 {
	y := envChain(x, f5, f150)
	bb := append(append([]int(nil), beats[:cnt]...), clampedEnd(beats, cnt, perInt(fs, bpm), len(y)))
	out := perBeat(y, bb, cnt, sum8)
	for i := range out {
		out[i] = out[i] * 4.0
	}
	return out
}

func midLevel(f500, f5 *cfilter, x []float64, beats []int, cnt int, bpm, fs float64) []float64 {
	y := envChain(x, f5, f500)
	return perBeat(y, fullBeats(beats, cnt, perInt(fs, bpm), len(y)), cnt, sum8)
}

func midPeak(s *stageC, x []float64, beats []int, cnt int, bpm, fs float64) []float64 {
	y := envChain(x, nil, &s.mpA, &s.mpB, &s.mpC, &s.mpD)
	z := make([]float64, len(y))
	s.mp10.filter1(y, z)
	return perBeat(z, fullBeats(beats, cnt, perInt(fs, bpm), len(x)), cnt, lastMax)
}

func allLevel(x []float64, beats []int, cnt int, bpm, fs float64) []float64 {
	y := append([]float64(nil), x...)
	absInPlace(y)
	return perBeat(y, fullBeats(beats, cnt, perInt(fs, bpm), len(y)), cnt, lastMax)
}

func maxAbs(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	a := append([]float64(nil), v...)
	absInPlace(a)
	return lastMax(a)
}

func allPower16(x []float64, beats []int, cnt int, bpm, fs float64) ([]float64, []float64) {
	per := float64(fs*60.0) / bpm
	q := cvt(fp.FMA(per, 0.25, 0.5))
	pm1 := cvt(per+0.5) - 1
	p, m := make([]float64, 4*cnt), make([]float64, 4*cnt)
	for k := 0; k < cnt; k++ {
		b := beats[k]
		e := pm1 + b
		if k < cnt-1 {
			e = beats[k+1]
		}
		segs := [4][2]int{{b, q}, {b + q, q}, {b + 2*q, q}, {b + 3*q, e - (b + 3*q)}}
		for j, sg := range segs {
			v := sl(x, sg[0]-1, sg[0]-1+sg[1])
			p[4*k+j] = sqsum8(v)
			m[4*k+j] = maxAbs(v)
		}
	}
	return p, m
}

func lowPower16At40(s *stageC, x []float64, beats []int, cnt int, bpm, fs float64) []float64 {
	y := run2(x, &s.lp40a, &s.lp40b, &s.lp40c, &s.lp40d)
	per := float64(fs*60.0) / bpm
	q := cvt(fp.FMA(per, 0.25, 0.5))
	pm1 := cvt(per+0.5) - 1
	out := make([]float64, 4*cnt)
	for k := 0; k < cnt; k++ {
		b := beats[k]
		e := pm1 + b
		if k+1 < cnt {
			e = beats[k+1]
		}
		out[4*k] = sqsum8(sl(y, b-1, b-1+q))
		out[4*k+1] = sqsum8(sl(y, b+q-1, b+2*q-1))
		out[4*k+2] = sqsum8(sl(y, b+2*q-1, b+3*q-1))
		w9 := b + 3*q
		if e-w9 > 0 {
			out[4*k+3] = sqsum8(sl(y, w9-1, e-1))
		}
	}
	if !(5512.45 < fs && fs < 5512.55) {
		for i := range out {
			out[i] = out[i] * 4.0
		}
	}
	return out
}

func divBand(s *stageC, x32, x8 []float64, b32, b8 []int, cnt int) ([]float64, []float64) {
	y1 := envChain(x32, nil, &s.db500a)
	y2 := envChain(x8, nil, &s.db500b)
	s.db5a.filter1(y1, y1)
	s.db5b.filter1(y2, y2)
	o1, o2 := make([]float64, cnt), make([]float64, cnt)
	for k := 0; k < cnt-1; k++ {
		o1[k] = sum8(sl(y1, b32[k]-1, b32[k+1]-1))
		o2[k] = sum8(sl(y2, b8[k]-1, b8[k+1]-1))
	}
	o1[cnt-1] = sum8(sl(y1, b32[cnt-1]-1, len(y1)))
	o2[cnt-1] = sum8(sl(y2, b8[cnt-1]-1, len(y2)))
	return o1, o2
}

func highPeak32(s *stageC, x []float64, beats []int, cnt int, fs, bpm float64) []float64 {
	y := envChain(x, &s.hp10, &s.hpA, &s.hpB, &s.hpC, &s.hpD)
	n := len(y)
	per := float64(fs*60.0) / bpm
	bb := append(append([]int(nil), beats[:cnt]...), clampedEnd(beats, cnt, cvt(per), n))
	q := cvt(fp.FMA(fp.Frintz(per+0.5), 0.125, 0.5))
	out := make([]float64, 8*cnt)
	for k := 0; k < cnt; k++ {
		b := bb[k]
		out[8*k] = lastMax(sl(y, b-1, b+q))
		for j := 1; j < 7; j++ {
			st := b + j*q + 1
			out[8*k+j] = lastMax(sl(y, st-1, st-1+q))
		}
		st := b + 7*q + 1
		out[8*k+7] = lastMax(sl(y, st-1, bb[k+1]-1))
	}
	return out
}

func hiHat(x []float64, beats []int, cnt int, bpm, fs float64) []uint8 {
	inv := 1.0 / fs
	v0, v1 := 0.0, 0.0
	var on []int
	for i, xi := range x {
		if xi < 0 {
			xi = -xi
		}
		c0, c1 := 2000.0, 1000.0
		if v0 > xi {
			c0 = 20.0
		}
		if v1 > xi {
			c1 = 13.333333333333334
		}
		t0, t1 := float64(c0*(xi-v0)), float64(c1*(xi-v1))
		v0, v1 = fp.FMA(t0, inv, v0), fp.FMA(t1, inv, v1)
		if v0 > v1 && v0 > 0.06 {
			on = append(on, i+1)
		}
	}
	thr := float64(fs*13.333333333333332) / bpm
	out := make([]uint8, cnt)
	last := 0
	for _, p := range on {
		if !(thr < float64(p-last)) {
			continue
		}
		last = p
		for k := 0; k < cnt-1; k++ {
			if beats[k] <= p && p < beats[k+1] {
				out[k]++
			}
		}
		if cnt >= 1 && beats[cnt-1] <= p {
			out[cnt-1]++
		}
	}
	return out
}
