package phrase

import (
	"math"
	"slices"
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

func secureSegments(sp []int, bp, nThr, offLong int) ([]int, []int) {
	n := len(sp)
	pos := make([]int, 2*n+1)
	kind := make([]int, 2*n+1)
	pos[0], kind[0] = 1, 10
	s0 := sp[0]
	firstThr := 18
	if nThr == 9 {
		firstThr = 10
	}
	var c1, c2 int
	if s0 < firstThr {
		pos[1] = bp + 4*s0 - 4
		kind[1] = 40
		c1, c2 = 1, 0
	} else {
		pos[1] = bp + 4*s0 - offLong
		pos[2] = bp + 4*s0 - 4
		kind[2], kind[1] = 40, 30
		c1, c2 = 0, 1
	}
	for i := 0; i < n-1; i++ {
		v := sp[i+1]
		if v-sp[i] >= nThr {
			u := c1 + 2*c2
			pos[u+1] = (bp - offLong) + 4*v
			pos[u+2] = (bp - 4) + 4*v
			kind[u+1], kind[u+2] = 30, 40
			c2++
		} else {
			c1++
			u := c1 + 2*c2
			pos[u] = (bp - 4) + 4*v
			kind[u] = 40
		}
	}
	var op, ok []int
	for i := range pos {
		if pos[i] != 0 {
			op = append(op, pos[i])
			ok = append(ok, kind[i])
		}
	}
	return op, ok
}

func blockAverage(seg []int, X, lowpeak []float64, bp int, lp4 []float64) ([]float64, []float64, []float64) {
	L := min(len(lowpeak), len(X))
	k := 0
	for j := len(seg) - 1; j >= 0; j-- {
		if seg[j] <= L {
			break
		}
		k++
	}
	m := len(seg) - k
	S := append(append([]int(nil), seg[:m]...), L+1)
	o1 := make([]float64, len(seg))
	o2 := make([]float64, len(seg))
	off := bp - 1
	D := make([]int, m+1)
	D[0] = 1
	if S[0]-off >= 2 {
		D[0] = S[0] - off
	}
	for i := 1; i <= m; i++ {
		D[i] = S[i] - off
	}
	clip := func(a []float64, lo, n int) []float64 {
		if n <= 0 || lo >= len(a) {
			return nil
		}
		return a[lo:min(lo+n, len(a))]
	}
	for i := 0; i < m; i++ {
		prev, cur := D[i], D[i+1]
		t := cvt(fp.FMA(float64(cur-prev), math.Float64frombits(0x3FA70A3D70A3D70A), 0.5))
		if t >= 4 {
			t = 4
		}
		lx := (cur - prev) - 4*t
		ll := S[i+1] - (4*t + S[i])
		if ll > 0 {
			o2[i] = sum8(clip(lowpeak, S[i]-1, ll)) / float64(ll)
		}
		if lx > 0 {
			o1[i] = sum8(clip(X, prev-1, lx)) / float64(lx)
		}
	}
	n5 := len(lp4)
	nb := max(sdiv(n5, 4), 0)
	o3 := make([]float64, nb)
	if n5 >= 4 {
		for j := 0; j < nb; j++ {
			o3[j] = sum8(lp4[4*j:4*j+4]) * 0.25
		}
	}
	return o1, o2, o3
}

func upSimpleloop(seg, kind []int, band1, band2, lpm []float64) ([]int, []float64) {
	n := len(seg)
	S := append(append([]int(nil), seg...), len(band1)+1)
	outI := make([]int, n)
	f1 := make([]float64, n)
	f2 := make([]float64, n)
	f3 := make([]float64, n)
	outF := make([]float64, n)
	w8 := func(j int) float64 { return sum8(band2[j-8:j]) * 0.125 }
	for i := 0; i < n; i++ {
		if kind[i] != 30 && kind[i] != 50 {
			continue
		}
		a, b := S[i], S[i+1]
		var mx, mn float64
		if b <= a+15 {
			f1[i], f2[i], f3[i] = 0, 0, 0
		} else {
			wmax := b - 8
			var wmin int
			if b <= a+31 {
				if a > b-8 {
					mx, mn, wmin = 0, 0, a
				} else {
					mx = 0
					d8 := 0.0
					for j := a + 7; j < b; j++ {
						s := w8(j)
						mx = fp.Fmaxnm(s, d8)
						if s > d8 {
							wmax = j - 7
						}
						d8 = mx
					}
					wmin = a
					d8 = mx
					for j := a + 7; j < b; j++ {
						s := w8(j)
						mn = fp.Fminnm(s, d8)
						if s < d8 {
							wmin = j - 7
						}
						d8 = mn
					}
				}
			} else {
				ln := b - a
				var mid int
				if ln >= 0 {
					mid = (ln >> 1) + a
				} else {
					mid = ((ln + 1) >> 1) + a
				}
				mx = 0
				if !(mid > b-8) {
					d8 := 0.0
					for j := mid + 7; j < b; j++ {
						s := w8(j)
						mx = fp.Fmaxnm(s, d8)
						if s > d8 {
							wmax = j - 7
						}
						d8 = mx
					}
				}
				if ln < 2 {
					mn, wmin = mx, a
				} else {
					wmin = a
					d8 := mx
					w28 := a - 1
					for {
						s := sum8(band2[w28:w28+8]) * 0.125
						cond := w28+2 < mid
						w28++
						mn = fp.Fminnm(s, d8)
						if s < d8 {
							wmin = w28
						}
						d8 = mn
						if !cond {
							break
						}
					}
				}
			}
			outF[i] = mx
			f1[i] = (sum8(band1[wmax-1:wmax+7]) - sum8(band1[wmin-1:wmin+7])) * 0.125
			f2[i] = mx - mn
			if wmax-wmin != 0 {
				f3[i] = (mx - mn) / float64(wmax-wmin)
			}
		}
		if !(lpm[i] < math.Float64frombits(0x3FC47AE147AE147B)) {
			continue
		}
		x1, x2, x3 := f1[i], f2[i], f3[i]
		setk := false
		switch {
		case x1 < 10.0 && x2 > 85.0 && x3 < 22.0 && x3 > 3.5:
			setk = true
		case x2-x1 > 150.0 && x2 > 85.0 && x3 < 22.0:
			setk = true
		case x2 > 85.0 && !(x3 >= 22.0) && x3 > 6.0:
			setk = true
		}
		if setk {
			kind[i] = 31
			outI[i] = a
		}
	}
	return outI, outF
}

var (
	t4pat = [16]uint8{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}
	t8pat = [16]uint8{1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0}
)

func patEq(pat []uint8, p int, t []uint8) bool {
	if p < 0 || p+len(t) > len(pat) {
		return false
	}
	for i, v := range t {
		if pat[p+i] != v {
			return false
		}
	}
	return true
}

func pyMod100(v int) int {
	r := v % 100
	if r < 0 {
		r += 100
	}
	return r
}

func up4816(pos, kind0 []int, pat []uint8) ([]int, []int, []int, []int, []int) {
	n := len(pos)
	K := append([]int(nil), kind0...)
	o1, o2, o3, o4 := make([]int, n), make([]int, n), make([]int, n), make([]int, n)
	w0, u25, s38 := 0, 0, 0
	for i := 0; i < n-1; i++ {
		m := pyMod100(kind0[i])
		if m != 10 && m != 11 && m != 30 && m != 31 && m != 50 && m != 51 {
			continue
		}
		a, b := pos[i], pos[i+1]
		nb4 := sdiv(b-a, 4)
		A := make([]int, nb4+8)
		at := func(j int) int {
			if j < 0 {
				j += len(A)
			}
			return A[j]
		}
		L := b - a - 1
		w8 := 0
		if L >= 3 {
			for j := 0; j < max(nb4, 1); j++ {
				p := 4*a - 4 + 16*j
				if patEq(pat, p, t4pat[:]) {
					A[j] = 4
				}
				if patEq(pat, p, t8pat[:]) {
					A[j] = 8
				} else if j >= 2 && A[j-1] == 8 {
					if A[j-2] == 8 {
						if patEq(pat, p+2, []uint8{1, 1}) {
							A[j] = 16
						}
					} else if patEq(pat, p, []uint8{1, 1, 1, 1}) {
						A[j] = 16
					}
				}
			}
			w12, w14 := 0, 0
			for j := 0; j < max(nb4, 1); j++ {
				if A[j] != 8 {
					continue
				}
				if w14 != 0 {
					break
				}
				x1 := j + 1
				if x1 >= nb4 {
					w14 = 1
					u25 = x1
					continue
				}
				u25 = x1
				if A[j+1] != 8 {
					c := 0
					if x1 > 1 {
						c = 1
					}
					w8 |= c
					if c != 0 {
						w0 = j
					}
					s38 = j + 2
					w14, w12 = 1, 1
				} else {
					j3, j5 := j+3, j+5
					w16 := w12
					if j3 < nb4 {
						w16 = 1
					}
					w15 := s38
					if j3 < nb4 {
						w15 = j3
					}
					w12b := w12
					if j5 < nb4 {
						w12b = 1
					}
					w17 := s38
					if j5 < nb4 {
						w17 = j5
					}
					w14 = 1
					if A[j+2] != 8 {
						w12, s38 = w16, w15
					} else {
						w12, s38 = w12b, w17
					}
				}
			}
			if w12 != 0 && s38 <= nb4 && at(s38-1) == 16 {
				dd := s38 - u25
				w10 := -16
				if dd == 1 {
					w10 = -8
				} else if dd > 2 {
					w10 = -32
				}
				K[i] = 32
				w13 := a + 4*u25
				w14_ := w13 - 4
				v := w10 + w14_
				if v < pos[i] {
					v = w13 - 8
				}
				o1[i], o2[i], o3[i], o4[i] = v, v, w14_, a+(s38-1)*4
			}
		}
		if K[i] == 32 {
			continue
		}
		if !(w8 != 0 && w0 > 0) || L < 35 {
			continue
		}
		if at(w0-1) != 4 || w0 != nb4-2 {
			continue
		}
		K[i] = 32
		v := a + 4*(w0-1)
		o1[i], o2[i], o3[i], o4[i] = v, v, v+4, v+8
	}
	wrapK := func(j int) int {
		if j < 0 {
			j += len(kind0)
		}
		return kind0[j]
	}
	wrapPos := func(j int) int {
		if j < 0 {
			j += len(pos)
		}
		return pos[j]
	}
	for e := range kind0 {
		if kind0[e] != 40 {
			continue
		}
		m := pyMod100(wrapK(e - 1))
		f := math.Float64frombits(0x3FECCCCCCCCCCCCD)
		if (m &^ 1) == 10 {
			f = math.Float64frombits(0x3FEB333333333333)
		}
		a, b := wrapPos(e-1), pos[e]
		L4 := b - a
		ei := e - 1
		if ei < 0 {
			ei += n
		}
		if K[ei] == 32 {
			continue
		}
		if !(m == 30 || m == 31 || (L4 >= 36 && (m&^1) == 10)) {
			continue
		}
		nb := sdiv(L4, 4)
		C := make([]int, max(nb, 0))
		if L4 >= 4 {
			for j := 0; j < nb; j++ {
				p := 4*a - 4 + 16*j
				s := 0
				for q := p; q < p+16 && q < len(pat); q++ {
					if q >= 0 {
						s += int(pat[q])
					}
				}
				C[j] = s
			}
		}
		c := func(k int) float64 { return float64(C[nb-k]) }
		pe := pos[e]
		set32 := func(x1, x2, x3, x4 int) { K[ei], o1[ei], o2[ei], o3[ei], o4[ei] = 32, x1, x2, x3, x4 }
		set33 := func(x1 int) { K[ei], o1[ei], o2[ei], o3[ei], o4[ei] = 33, x1, 0, 0, 0 }
		switch {
		case (L4 &^ 31) == 32:
			d0 := ((c(8) + c(7)) + (c(6) + c(5))) * 0.25
			d1 := float64((c(4) + c(3)) * 0.5)
			d2 := c(2)
			if d0 <= d1*f && d1 <= f*d2 {
				set32(pe-32, pe-32, pe-16, pe-8)
			} else if d0 < (d1+d2)*0.5 {
				set33(pe - 32)
			}
		case L4 >= 64:
			s0 := (((c(16) + c(15)) + (c(14) + c(13))) + ((c(12) + c(11)) + c(10))) + c(9)
			s1 := (c(6) + c(5)) + (c(8) + c(7))
			s2 := (c(4) + c(3)) + c(2)
			d12, d13 := float64(s0*0.125), float64(s1*0.25)
			d14 := float64(s2 * math.Float64frombits(0x3FD555475A31A4BE))
			if d12 <= d13*f && d13 <= d14*f {
				set32(pe-48, pe-48, pe-32, pe-16)
			} else {
				cmax, cmin := C[0], C[0]
				for _, v := range C[:nb-1] {
					if v > cmax {
						cmax = v
					}
					if v < cmin {
						cmin = v
					}
				}
				if cmax-cmin > 4 {
					if !(d12 >= (d14+d13)*0.5) {
						set33(pe - 32)
					}
				} else if !(d13 > d14*f) {
					set33(pe - 32)
				}
			}
		case L4 >= 16:
			d0 := (c(4) + c(3)) * 0.5
			d1 := c(2)
			if d0 <= f*d1 {
				set32(pe-16, pe-16, pe-16, pe-8)
			} else if d0 < d1 {
				set33(pe - 16)
			}
		}
	}
	for i := 0; i < n-1; i++ {
		kv := kind0[i]
		if (pyMod100(kv)&^1) == 10 && (K[i]&^1) == 32 {
			K[i] = kv
		}
	}
	return K, o1, o2, o3, o4
}

func flatten(v []float64, count int) {
	prev := v[0]
	for k := 1; k <= count; k++ {
		cur := v[k]
		dd := math.Abs(prev - cur)
		if !(dd >= prev*0.1 && dd >= math.Float64frombits(0x3FA999999999999A)) {
			v[k] = prev
			cur = prev
		}
		prev = cur
	}
}

func typeGenreJudge(dur float64, lowpeak []float64, bp int, kind8, kind16 []int, genre int) (int, int) {
	n := len(lowpeak)
	nb4 := sdiv(n, 4)
	var w24, w28 int
	var d10, d9 float64
	if dur <= 600.0 {
		w24, w28, d10, d9 = 2, 1, 3.0, 1.5
	} else {
		d9 = dur * math.Float64frombits(0x3F71148FD9FD36F8)
		w28 = cvt(dur * math.Float64frombits(0x3F6B4784230FCF81))
		d10 = dur * math.Float64frombits(0x3F810F51AC9AFE1E)
		w24 = cvt(dur * math.Float64frombits(0x3F7B52007DD44135))
	}
	nn := max(nb4, 0)
	B := make([]float64, nn)
	cnt := max(nb4-1, 1)
	if n >= 8 {
		for k := 0; k < cnt; k++ {
			s := bp - 1 + 4*k
			B[k] = sum8(lowpeak[s:s+4]) * 0.25
		}
		flatten(B, cnt)
	}
	C := make([]float64, nn)
	if n >= 4 {
		for i := range C {
			C[i] = 1.0 - B[i]
		}
	}
	E := slices.Clone(C)
	po := findpeaksEx(C)
	pk, loc, wd := po.pks, po.locs, po.widths
	nc1 := len(C) - 1
	fill := func(lo, hi int, v float64) {
		for i := lo; i < hi && i < len(E); i++ {
			if i >= 0 {
				E[i] = v
			}
		}
	}
	w27, x26, w26 := 0, 0, 0
	if len(pk) >= 3 {
		x25 := len(pk) - 2
		for x25 >= 1 {
			if wd[x25] >= 4.0 {
				pk = append(pk[:x25:x25], pk[x25+1:]...)
				loc = append(loc[:x25:x25], loc[x25+1:]...)
				wd = append(wd[:x25:x25], wd[x25+1:]...)
				x25--
				continue
			}
			L := loc[x25]
			j := L - 1
			for L+(j-(L-1)) >= 2 {
				if C[j] > C[j-1] {
					j--
				} else {
					w27 = j
					break
				}
			}
			j = L - 1
			w10 := L
			for j < nc1 {
				if C[j] <= C[j+1] {
					j++
				} else {
					w10 = j
					break
				}
			}
			w8 := x26
			jj := w10
			for q := 0; q < max(w10, nc1)-w10; q++ {
				if C[jj] > C[jj+1] {
					jj++
				} else {
					w8 = jj
					break
				}
			}
			noint := w27 >= w8 || w27+1 == w8
			if !noint {
				fill(w27+1, w8, E[w27])
			}
			x26 = w8
			x25--
		}
		w26 = x26
	}
	npk := len(pk)
	if npk >= 1 && loc[0] >= 1 {
		L0 := loc[0]
		x9, w8 := L0, 0
		for x9 >= 2 {
			if C[x9-1] > C[x9-2] {
				x9--
			} else {
				w8 = x9 - 1
				break
			}
		}
		j := L0 - 1
		w15, x14 := L0-1, L0-1
		for j < nc1 {
			if C[j] <= C[j+1] {
				j++
			} else {
				w15, x14 = j, j
				break
			}
		}
		w15 = max(w15, nc1)
		r := w26
		jj := x14
		for q := 0; q < w15-x14; q++ {
			if C[jj] > C[jj+1] {
				jj++
			} else {
				r = jj
				break
			}
		}
		w15 = r
		if C[w8] > C[w15] {
			if w8 < w15 {
				fill(w8, w15, E[w8])
			}
		} else if w8+1 < w15 {
			fill(w8+1, w15, E[w15])
		}
		if npk >= 2 {
			Ll := loc[npk-1]
			x14 := Ll
			for x14 >= 2 {
				if C[x14-1] > C[x14-2] {
					x14--
				} else {
					w8 = x14 - 1
					break
				}
			}
			j := Ll - 1
			w12, x13 := Ll-1, Ll-1
			for j < nc1 {
				if C[j] <= C[j+1] {
					j++
				} else {
					w12, x13 = j, j
					break
				}
			}
			w12 = max(w12, nc1)
			r, x9 := nc1, nc1
			jj := x13
			for q := 0; q < w12-x13; q++ {
				if C[jj] > C[jj+1] {
					jj++
				} else {
					r, x9 = jj, jj
					break
				}
			}
			w12 = r
			if C[w8] > C[x9] {
				if w8 < w12 {
					fill(w8, x9, E[w8])
				}
			} else if w8+1 < w12 {
				fill(w8+1, w12, E[x9])
			}
		}
	}
	if n >= 4 {
		for i := range E {
			E[i] = 1.0 - E[i]
		}
	}
	if n >= 8 {
		flatten(E, cnt)
	}
	F := make([]float64, nn)
	if n >= 8 {
		for i := 0; i < cnt; i++ {
			F[i] = E[i+1] - E[i]
		}
	}
	if len(F) >= 35 {
		for len(F) > nb4-17 {
			F = F[:len(F)-1]
		}
		F = F[16:]
	}
	sort.SliceStable(F, func(a, b int) bool { return F[a] > F[b] })
	m := len(F)
	half := m >> 1
	w11 := (m &^ 1) - 1
	G := make([]float64, m)
	H := make([]float64, m)
	if half < w11 {
		for i := 0; i < half-1; i++ {
			G[half+i] = F[i]
		}
	}
	if m >= 2 {
		for i := 0; i < half; i++ {
			G[half-1-i] = F[i]
		}
	}
	if half < w11 {
		for i := 0; i < half-1; i++ {
			H[half+i] = -F[m-1-i]
		}
	}
	if m >= 2 {
		for i := 0; i < half; i++ {
			H[half-1-i] = -F[m-1-i]
		}
	}
	p1 := findpeaksEx(G)
	p2 := findpeaksEx(H)
	score := fp.FMA(p2.widths[0], p2.pks[0], float64(p1.widths[0]*p1.pks[0]))
	c31 := 0
	for _, v := range kind8 {
		if v == 31 {
			c31++
		}
	}
	c33 := 0
	for i := 1; i < len(kind16); i++ {
		if kind16[i] == 32 || (kind16[i] == 33 && kind16[i-1] != 10) {
			c33++
		}
	}
	if score >= d10 || c31 >= w24 || c33 >= w28 {
		return 1, 1
	}
	if score < d9 {
		return genre, 2
	}
	return genre, 1
}
