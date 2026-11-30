package focus

import (
	"math"
	"slices"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

var (
	t0p005 = kd(0x3f747ae147ae147b)
	t0p1   = kd(0x3fb999999999999a)
	t0p2   = kd(0x3fc999999999999a)
	t0p35  = kd(0x3fd6666666666666)
	t0p7   = kd(0x3fe6666666666666)
	tEps   = 0x1p-52
)

// ! FMAXNM as used by the tail: a NaN operand loses, max(+0, -0) = +0, ties return the second operand.
func fmaxnmT(a, b float64) float64 {
	if a != a {
		return b
	}
	if b != b {
		return a
	}
	if a == 0 && b == 0 {
		if !math.Signbit(a) || !math.Signbit(b) {
			return 0
		}
		return math.Copysign(0, -1)
	}
	if a > b {
		return a
	}
	return b
}

func vsumLanes(n int, val func(i int) float64, step func(v, acc float64) float64) float64 {
	nv := 0
	if n >= 8 {
		nv = n &^ 7
	}
	s := 0.0
	if nv > 0 {
		var acc [4][2]float64
		for b := 0; b < nv; b += 8 {
			for k := 0; k < 4; k++ {
				for l := 0; l < 2; l++ {
					acc[k][l] = step(val(b+2*k+l), acc[k][l])
				}
			}
		}
		t0, t1 := acc[1][0]+acc[0][0], acc[1][1]+acc[0][1]
		t0, t1 = acc[2][0]+t0, acc[2][1]+t1
		t0, t1 = acc[3][0]+t0, acc[3][1]+t1
		s = t0 + t1
	}
	for i := nv; i < n; i++ {
		s = step(val(i), s)
	}
	return s
}

func vsumAbs(xs []float64) float64 {
	return vsumLanes(len(xs), func(i int) float64 { return math.Abs(xs[i]) },
		func(v, acc float64) float64 { return v + acc })
}

func vsumsqDev(xs []float64, mean float64) float64 {
	return vsumLanes(len(xs), func(i int) float64 { return math.Abs(xs[i]) - mean },
		func(v, acc float64) float64 { return fp.FMA(v, v, acc) })
}

// ! The binary's exchange sort: for i, for j > i, swap unless a[i] >= a[j].
func xsortDesc(a []float64, co []int32, limit int) {
	n := len(a)
	last := n - 1
	if limit >= 0 {
		last = min(limit, n-1)
	}
	for i := 0; i < last; i++ {
		for j := i + 1; j < n; j++ {
			if !(a[i] >= a[j]) {
				a[i], a[j] = a[j], a[i]
				if co != nil {
					co[i], co[j] = co[j], co[i]
				}
			}
		}
	}
}

func medianDesc(vals []float64) float64 {
	s := slices.Clone(vals)
	if slices.ContainsFunc(s, func(v float64) bool { return v != v }) {
		xsortDesc(s, nil, -1)
	} else {
		slices.Sort(s)
		slices.Reverse(s)
	}
	n := len(s)
	if n&1 != 0 {
		return s[n>>1]
	}
	return (s[n/2] + s[n/2-1]) * 0.5
}

func nxt(nb int32) int32 {
	if nb > 3 {
		return nb - 3
	}
	return nb + 1
}

func prv(nb int32) int32 {
	if nb < 2 {
		return nb + 3
	}
	return nb - 1
}

func hist(vals []int32) [4]int {
	var h [4]int
	for _, v := range vals {
		if 1 <= v && v <= 4 {
			h[v-1]++
		}
	}
	return h
}

// ! Analyzer::analyzeFocus tail 1011820ec..101184cf4
func Tail(beats []BeatInfo, bpm float32, sr int32, u *uba.UnitBeatAdjust) float32 {
	N := len(beats)
	if N < 14 {
		raise(ErrTailShort)
	}
	if u == nil {
		raise(ErrNeedUBA)
	}
	pos := make([]int32, N)
	nb := make([]int32, N)
	for i, b := range beats {
		pos[i], nb[i] = b.Pos, b.NumBar
	}
	bpmD := float64(bpm)

	L := make([]float64, N+2)
	A := make([]float64, N+2)
	pos0 := pos[0]
	sr60 := float64(sr) * 60.0
	d9 := float64(bpmD*float64(pos0)) / sr60
	pre := d9 >= 0.5
	if pre {
		d10 := 120.0
		if pos0 != 0 {
			d10 = sr60 / float64(pos0)
		}
		s8 := float32(d10)
		v := u.CalcLowInteg(s8*0.5, 0)
		L[0] = float64(v*d10) / bpmD
		v = u.CalcAllInteg(s8, 0)
		A[0] = float64(v*d10) / bpmD
	}
	hb := bpm * 0.5
	for i := 0; i < N; i++ {
		v := u.CalcLowInteg(hb, pos[i])
		if (v < 0.0 || v != v) && i != 0 {
			v = 0.0
		}
		L[i+1] = v
	}
	for i := 0; i < N; i++ {
		v := u.CalcAllInteg(bpm, pos[i])
		if (v < 0.0 || v != v) && i != 0 {
			v = 0.0
		}
		A[i+1] = v
	}

	diffNorm := func(X []float64) []float64 {
		d := make([]float64, N+2)
		d[0] = X[0]
		for i := 1; i < N+2; i++ {
			d[i] = X[i] - X[i-1]
		}
		mx := fmaxnmT(d[0], 0.0)
		for i := 1; i <= N; i++ {
			mx = fmaxnmT(mx, d[i])
		}
		if math.Abs(mx) > tEps {
			d[0] = d[0] / mx
			r := 1.0 / mx
			for i := 1; i <= N; i++ {
				d[i] = d[i] * r
			}
		}
		return d
	}
	dL := diffNorm(L)
	dA := diffNorm(A)

	backMax := func(d []float64) int {
		m := make([]float64, N+2)
		m[N+1] = math.Abs(d[N+1])
		for i := N; i >= 0; i-- {
			m[i] = fmaxnmT(m[i+1], math.Abs(d[i]))
		}
		D := make([]float64, N+1)
		for i := range D {
			D[i] = m[i] - m[i+1]
		}
		j1 := 0
		for j := N + 1; j >= 0; j-- {
			if m[j] > t0p7 {
				j1 = j + 1
				break
			}
		}
		var arr [4]int
		cnt := 0
		for idx := j1; idx < N; idx++ {
			if D[idx] > t0p005 {
				if cnt <= 3 {
					arr[cnt] = idx
				}
				cnt++
			}
		}
		if cnt > 4 {
			return 1
		}
		for k := 0; k < max(cnt-1, 0); k++ {
			if arr[k+1]-arr[k] != 1 {
				return 1
			}
		}
		return 0
	}
	flagL := backMax(dL)
	flagA := backMax(dA)

	W := min(N, 48)
	mapIdx := func(i int) int32 {
		if i == 0 {
			return prv(nb[0])
		}
		return nb[i-1]
	}
	var nbL35, nbAthr int32
	if pre {
		for i := 0; i <= N; i++ {
			if dL[i] > t0p35 {
				nbL35 = mapIdx(i)
				break
			}
		}
		seg := dA[0 : W+1]
		cntd := float64(W + 1)
		mean := vsumAbs(seg) / cntd
		vr := vsumsqDev(seg, mean)
		thr := fp.FMA(math.Sqrt(vr/cntd), 1.5, mean)
		for i := 0; i <= N; i++ {
			if dA[i] > thr {
				nbAthr = mapIdx(i)
				break
			}
		}
	} else {
		for j := 0; j < N; j++ {
			if dL[j+1] > t0p35 {
				nbL35 = nb[j]
				break
			}
		}
		seg := dA[1 : W+1]
		cntd := float64(W)
		mean := vsumAbs(seg) / cntd
		vr := vsumsqDev(seg, mean)
		thr := fp.FMA(math.Sqrt(vr/cntd), 1.5, mean)
		for j := 0; j < N; j++ {
			if dA[j+1] > thr {
				nbAthr = nb[j]
				break
			}
		}
	}

	tailNb := func(d []float64) int32 {
		seq := make([]float64, 0, W)
		for k := N + 1; k > N+1-W; k-- {
			seq = append(seq, d[k])
		}
		cntd := float64(W)
		mean := vsumAbs(seq) / cntd
		vr := vsumsqDev(seq, mean)
		thr := fp.FMA(math.Sqrt(vr/cntd), -0.5, -mean)
		for k := N + 1; k > 1; k-- {
			if d[k] < thr {
				if k <= N {
					return nb[k-1]
				}
				return nxt(nb[N-1])
			}
		}
		return 0
	}
	tailL := tailNb(dL)
	tailA := tailNb(dA)

	peaks := func(x []float64, med float64) []int32 {
		var P []int
		var Q []int32
		for _, add := range []float64{t0p2, t0p1} {
			thr := med + add
			P, Q = P[:0], Q[:0]
			for k := 1; k < N+2; k++ {
				if x[k] > thr {
					P = append(P, k)
					if k <= N {
						Q = append(Q, nb[k-1])
					} else {
						Q = append(Q, nxt(nb[N-1]))
					}
				}
			}
			if len(P) > 4 {
				break
			}
		}
		if len(P) == 0 {
			return nil
		}
		C := []int32{Q[0]}
		for k := 1; k < len(P); k++ {
			ok := true
			for m := 1; m <= min(k, 4); m++ {
				if !(P[k]-P[k-m] >= 5) {
					ok = false
					break
				}
			}
			if ok {
				C = append(C, Q[k])
			}
		}
		return C
	}
	absAll := func(x []float64) []float64 {
		o := make([]float64, len(x))
		for i, v := range x {
			o[i] = math.Abs(v)
		}
		return o
	}

	medL := medianDesc(absAll(dL))
	Ce := peaks(dL, medL)
	var e [4]int
	if len(Ce) > 1 {
		e = hist(Ce)
	}

	a := slices.Clone(L)
	nbext := append(slices.Clone(nb), nxt(nb[N-1]), 0)
	if nb[N-1] <= 2 {
		nbext[N+1] = nb[N-1] + 2
	} else {
		nbext[N+1] = nb[N-1] - 2
	}
	xsortDesc(a, nbext, 16)
	c := hist(nbext[:16])

	dv := []int32{nbL35, nbAthr}
	if flagL == 0 {
		dv = append(dv, tailL)
	}
	if flagA == 0 {
		dv = append(dv, tailA)
	}
	d := hist(dv)
	d1, d2, d3, d4 := d[0], d[1], d[2], d[3]
	w9 := max(d1, d2)
	first := 0
	if d1 < d2 {
		first = 1
	}
	if w9 < d3 {
		first = 2
	}
	mx3 := max(w9, d3)
	if d4 > mx3 {
		first = 3
	}
	dmax := max(mx3, d4)
	last := 0
	for i := 0; i < 4; i++ {
		if d[i] == dmax {
			last = i
		}
	}

	e1, e2, e3, e4 := e[0], e[1], e[2], e[3]
	w12 := max(e1, 0)
	w11 := max(w12, e2)
	w8 := 0
	if w12 < e2 {
		w8 = 1
	}
	if w11 < e3 {
		w8 = 2
	}
	w10 := max(w11, e3)
	if w10 < e4 {
		w8 = 3
	}
	var s11 int
	if w8 == 2 {
		s11 = w11
	} else {
		var s12 int
		switch {
		case w8 == 1:
			s12 = w12
		case w8 != 0:
			s12 = w11
		default:
			s12 = max(e2, 0)
		}
		s11 = max(s12, e3)
	}
	second := max(s11, e4)
	if w10 < e4 {
		second = s11
	}
	top := max(w10, e4)
	var w21 int
	if absInt(top-second) <= 10 && second > 4 {
		Ln := slices.Clone(L)
		mx := 0.0
		for i := 0; i <= N; i++ {
			mx = fmaxnmT(mx, Ln[i])
		}
		if math.Abs(mx) > tEps {
			r := 1.0 / mx
			for i := 0; i <= N; i++ {
				Ln[i] = Ln[i] * r
			}
		}
		medLn := medianDesc(absAll(Ln))
		Cg := peaks(Ln, medLn)
		var g [4]int
		if len(Cg) > 1 {
			g = hist(Cg)
		}
		t := 0
		if g[0] > 0 {
			t = 1
		}
		m := max(g[0], 0)
		for k := 1; k <= 3; k++ {
			if m < g[k] {
				t = k + 1
			}
			m = max(m, g[k])
		}
		w21 = t
	} else {
		w21 = w8 + 1
	}

	apply := func(f func(v int32) int32) {
		for i := range beats {
			beats[i].NumBar = f(nb[i])
		}
	}
	shift2 := func(v int32) int32 { return prv(v) }
	shift3 := func(v int32) int32 {
		if v <= 2 {
			return v + 2
		}
		return v - 2
	}
	shift4 := func(v int32) int32 {
		if v >= 4 {
			return v - 3
		}
		return v + 1
	}
	rot := func(k int32) func(int32) int32 {
		return func(v int32) int32 {
			if v+k < 1 {
				return v + k + 4
			}
			return v + k
		}
	}

	if e1 != 0 && e2 == 0 && e3 == 0 && e4 == 0 {
		return bpm
	}
	if e1 == 0 && e2 != 0 && e3 == 0 && e4 == 0 {
		apply(shift2)
		return bpm
	}
	if (e1|e2) == 0 && e3 != 0 && e4 == 0 {
		apply(shift3)
		return bpm
	}
	if (e1|e2) == 0 && e3 == 0 && e4 != 0 {
		apply(shift4)
		return bpm
	}
	if first == 0 && e1 != 0 && e2 <= 1 && e3 <= 1 && e4 < 2 {
		return bpm
	}
	if (first == 1 || last == 1) && e1 <= 1 && e2 != 0 && e3 <= 1 && e4 <= 1 {
		apply(shift2)
		return bpm
	}
	if (first == 2 || last == 2) && e1 <= 1 && e2 <= 1 && e3 != 0 && e4 <= 1 {
		apply(shift3)
		return bpm
	}
	if (last == 3 || d4 > mx3) && e1 <= 1 && e2 <= 1 && e3 <= 10 && e4 != 0 {
		apply(shift4)
		return bpm
	}
	if nbL35 != 1 {
		sameA := nbL35 == nbAthr
		w10c := sameA && nbL35 == tailL
		if w10c && nbL35 == tailA {
			apply(rot(1 - nbL35))
			return bpm
		}
		w11c := sameA && nbL35 == prv(tailL)
		w9c := nbL35 == tailA
		w8c := nbL35 == prv(tailA)
		if (w11c && w8c) || (w11c && w9c) || (w10c && w8c) {
			apply(rot(1 - nbL35))
			return bpm
		}
	}
	if first == 0 && last == 0 && w21 == 1 {
		return bpm
	}
	if (first != 0 && first+1 == w21) || (last >= 1 && last+1 == w21) {
		apply(rot(int32(1 - w21)))
		return bpm
	}
	c1, c2, c3, c4 := c[0], c[1], c[2], c[3]
	if d1 != 0 && c1 != 0 && c2 == 0 && c3 == 0 && c4 == 0 {
		return bpm
	}
	if d2 != 0 && c1 == 0 && c2 != 0 && c3 == 0 && c4 == 0 {
		apply(shift2)
		return bpm
	}
	if d3 != 0 && c1 == 0 && c2 == 0 && c3 != 0 && c4 == 0 {
		apply(shift3)
		return bpm
	}
	if d4 != 0 && c1 == 0 && c2 == 0 && c3 == 0 && c4 != 0 {
		apply(shift4)
		return bpm
	}
	if first != 0 && first == last {
		apply(rot(int32(-first)))
		return bpm
	}
	return bpm
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
