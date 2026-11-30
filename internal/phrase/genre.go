package phrase

import (
	"math"
	"sort"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

func calcMaxLevelRatio(a []float64) float64 {
	n := len(a)
	g := sdiv(n, 16)
	if n < 16 {
		return 0
	}
	c := 0
	for k := 0; k < g; k++ {
		if firstMax(a[16*k:16*k+16]) >= math.Float64frombits(0x3FEC851EB851EB85) {
			c++
		}
	}
	return float64(c) / float64(g)
}

func detectBPM128(bpm float64) (int, int) {
	if bpm >= 127.04 && bpm <= math.Float64frombits(0x40601EB851EB851F) {
		return 1, 0
	}
	if bpm >= math.Float64frombits(0x40608A8F9096BB99) && bpm <= math.Float64frombits(0x4060CA8F27BB2FED) {
		return 1, 0
	}
	if !(bpm < 122.88) && !(bpm > 133.12) {
		return 0, 1
	}
	if bpm < math.Float64frombits(0x405FFFCB923A29C8) || bpm > math.Float64frombits(0x40615538EF34D6A2) {
		return 0, 0
	}
	return 0, 1
}

func detectTenkeiGenre1(bpm float64, dotted int) int {
	if bpm >= math.Float64frombits(0x4058066666666666) && bpm <= math.Float64frombits(0x405A40A3D70A3D71) && dotted == 1 {
		return 1
	}
	return 0
}

func detectSlowrock(A, B []uint8) int {
	n := len(A)
	if n <= 32 {
		return 0
	}
	both := func(k int, v uint8) bool { return A[k] == v && B[k] == v }
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	cnt, last := 0, 0
	for t := 18; t < n-14; t++ {
		i := t - 18
		if !both(i, 1) {
			continue
		}
		ok := true
		for _, jl := range [][2]int{{2, 15}, {3, 14}, {4, 13}, {5, 12}, {6, 11}} {
			if t-jl[1] > n || !both(i+jl[0], 0) {
				ok = false
				break
			}
		}
		if !ok || t-10 > n {
			continue
		}
		w := b2i(A[i+7] == 0 && B[i+7] == 1)
		if t-9 <= n {
			if A[i+8] == 0 {
				w += b2i(B[i+8] == 1)
			}
			if t-8 <= n && A[i+9] == 0 {
				w += b2i(B[i+9] == 1)
			}
		}
		if w == 0 {
			continue
		}
		for _, jl := range [][2]int{{10, 7}, {11, 6}, {12, 5}, {13, 4}, {14, 3}} {
			if t-jl[1] > n || !both(i+jl[0], 0) {
				ok = false
				break
			}
		}
		if !ok || t-2 > n {
			continue
		}
		w = b2i(A[i+15] == 1 && B[i+15] == 1)
		if t-1 <= n {
			if A[i+16] == 1 {
				w += b2i(B[i+16] == 1)
			}
			if t <= n && A[i+17] == 1 {
				w += b2i(B[i+17] == 1)
			}
		}
		if w == 0 {
			continue
		}
		if i == last || i+1 == last || i+2 == last {
			cnt++
			last = 0
		} else {
			last = t - 1
		}
	}
	return b2i(cnt > 1)
}

func detectComp(A, B []float64, pat []uint8, bp int) (float64, float64) {
	o := 4*bp - 4
	M := len(pat) - o
	if M < 128 {
		return math.Float64frombits(0x3FB999999999999A), math.Float64frombits(0x3FD3333333333333)
	}
	nblk := sdiv(M, 128)
	nB := len(B)
	lim := nB - o
	rOut := make([]float64, nblk)
	aOut := make([]float64, nblk)
	for b := 0; b < nblk; b++ {
		sB, sA := 0.0, 0.0
		cnt, last := 0, 0
		for j := 0; j < 128; j++ {
			if pat[128*b+j] != 1 {
				continue
			}
			idx := o + 1 + 128*b + j
			if 128*b+j+1 != last && idx <= nB {
				sB = B[o+128*b+j] + sB
				sA = A[o+128*b+j] + sA
			}
			cnt++
			if idx > lim {
				last = 0
			} else {
				if idx < nB {
					sB = B[idx] + sB
					sA = A[idx] + sA
				}
				last = 128*b + j + 2
			}
		}
		tot := sum8(B[o+128*b : o+128*b+128])
		if cnt <= 0 {
			continue
		}
		rest := 0.0
		if cnt < 128 {
			if cnt < 4 {
				continue
			}
			rest = (tot - sB) / float64(128-cnt)
		}
		m := sB / float64(cnt)
		t := rest + m
		r := 0.0
		if t > 0 {
			r = rest / t
		}
		rOut[b] = r
		aOut[b] = sA / float64(cnt)
	}
	return firstMax(rOut), firstMax(aOut) * math.Float64frombits(0x3F7ECAB39ED1B27D)
}

func tree16(acc float64, v []float64) float64 {
	s := acc + v[0]
	s = s + (v[1] + v[2])
	s = s + ((v[3] + v[4]) + v[5])
	s = s + (((v[6] + v[7]) + v[8]) + v[9])
	s = s + ((((v[10] + v[11]) + v[12]) + v[13]) + v[14])
	return s + v[15]
}

func detectFadeout(A, B []float64) int {
	n := len(A)
	if n <= 0x60F {
		return 0
	}
	var accA, accB [32]float64
	base := (n &^ 15) - 0x210
	for it := 0; it < 32; it++ {
		s := base + 16*it
		accA[it] = tree16(accA[it], A[s:s+16])
		accB[it] = tree16(accB[it], B[s:s+16])
	}
	var X, Y [16]float64
	X[0] = accB[0] + accB[1]
	Y[0] = accA[0] + accA[1]
	for k := 1; k < 16; k++ {
		X[k] = (0.0 + accB[2*k]) + accB[2*k+1]
		Y[k] = (0.0 + accA[2*k]) + accA[2*k+1]
	}
	var r [15]float64
	small := false
	for _, x := range X {
		if x < math.Float64frombits(0x3E7AD7F29ABCAF48) {
			small = true
		}
	}
	if !small {
		for k := 0; k < 15; k++ {
			r[k] = Y[k] / X[k]
		}
	}
	mx := X[0]
	for _, x := range X[1:] {
		mx = fp.Fmaxnm(mx, x)
	}
	if X[15] >= mx*0.001 || X[14] <= X[15] {
		return 0
	}
	mn, mx2 := r[0], r[0]
	for _, v := range r[1:12] {
		mn = fp.Fminnm(mn, v)
	}
	for _, v := range r[1:12] {
		mx2 = fp.Fmaxnm(mx2, v)
	}
	if mn > r[14] || r[14] > mx2 || X[13] <= X[14] || mn > r[13] || r[13] > mx2 || X[12] <= X[13] {
		return 0
	}
	if mn <= r[12] && r[12] <= mx2 {
		return 1
	}
	return 0
}

func tree16b(f []float64) float64 {
	a := (f[1] + f[0]) + (f[2] + f[3])
	a = a + ((f[4] + f[5]) + f[6])
	a = a + (((f[7] + f[8]) + f[9]) + f[10])
	return a + ((((f[11] + f[12]) + f[13]) + f[14]) + f[15])
}

type ctlpr struct {
	m1, m2      float64
	r           float64
	ratio, sums []float64
}

func calcTrackLowPowerRatio(A, B []float64, nb int) ctlpr {
	sA, sB := sum8(A), sum8(B)
	r := 1.0
	if sB > 0 {
		r = math.Sqrt(sA / sB)
	}
	nb4 := sdiv(nb, 4)
	if nb < 4 {
		return ctlpr{r: r, ratio: make([]float64, 1), sums: make([]float64, 1)}
	}
	ratio := make([]float64, nb4)
	sums := make([]float64, nb4)
	for k := 0; k < nb4; k++ {
		a := tree16b(A[16*k : 16*k+16])
		b := tree16b(B[16*k : 16*k+16])
		sums[k] = a
		if b > 0 {
			ratio[k] = a / b
		}
	}
	if nb > 127 {
		g := (nb >> 6) - 1
		m1, m2 := 0.0, 0.0
		for j := 0; j < g; j++ {
			v1 := tree16b(ratio[16*j:16*j+16]) * 0.0625
			v2 := tree16b(sums[16*j:16*j+16]) * 0.0625
			if j == 0 || v1 > m1 {
				m1 = v1
			}
			if j == 0 || v2 > m2 {
				m2 = v2
			}
		}
		return ctlpr{m1: m1, m2: m2, r: r, ratio: ratio, sums: sums}
	}
	return ctlpr{m1: sum8(ratio) / float64(nb4), m2: sum8(sums) / float64(nb4), r: r, ratio: ratio, sums: sums}
}

func detectSlowTempo(fs, bpm float64, A []float64, spos, beats8 []int, nb, cnt, first int) (int, int) {
	P := make([]float64, len(spos))
	for i, v := range spos {
		P[i] = float64(v)
	}
	last := first + cnt
	per := 0.0
	if bpm == 0 {
		per = fs * 0.5
	} else {
		per = float64(fs*60.0) / bpm
	}
	o9f4 := 0
	n := len(A)
	if n > 0 {
		mean := sum8(A) / float64(n)
		if n >= 4 && last-2 >= first {
			q := float64(cvt(float64(per*0.25) + 0.5))
			q3 := q * 3.0
			p8 := per * 0.125
			P1 := cvt(per + 0.5)
			inv := 1.0 / float64(P1)
			lo2, hi2, lo1, hi1 := per*1.875, per*2.125, per*0.875, per*1.125
			var out []int
			for k := 0; k < n-3; k++ {
				if !(A[k] > mean) {
					continue
				}
				s0 := float64(beats8[4*k])
				e := nb - 1
				if 4*k+32 < nb {
					e = 4*k + 31
				}
				s1 := float64(beats8[e])
				j := first - 1
				for {
					v := P[j]
					if v >= s0 && v <= s1 {
						t := float64((v - s0) * inv)
						fr := t - float64(cvt(t)*P1)
						w1 := fr >= q && fr <= q3
						if j+2 < last {
							dd := P[j+1] - v
							if (dd > p8 && dd > lo2 && dd < hi2) && !w1 && len(out) <= 63 {
								out = append(out, 0)
							}
							if dd > p8 && dd > lo1 && dd < hi1 && w1 && len(out) <= 63 {
								out = append(out, 1)
							}
						}
					}
					j++
					if !(v <= s1 && j < last-2) {
						break
					}
				}
				if len(out) > 63 {
					break
				}
			}
			if len(out) > 0 {
				s := 0
				for _, v := range out {
					s += v
				}
				if float64(s)/float64(len(out)) > 0.5 {
					o9f4 = 1
				}
			}
		}
	}
	o758 := 0
	if o9f4 == 0 && bpm < 83.9 {
		o758 = 1
	}
	return o758, o9f4
}

func genreDevideOverall(rLP, maxlev, m2a, m2b, comp2 float64, slowrock, slowtempo, k4, k5, k6, k3,
	fadeout, bpm128a, bpm128b, tenkei int) int {
	c3a := comp2 < math.Float64frombits(0x3FE39C0EBEDFA440) && slowtempo == 1
	if !(rLP >= math.Float64frombits(0x3FD977318FC50481)) || slowrock == 1 || c3a {
		return 3
	}
	if fadeout == 1 {
		return 2
	}
	s := fp.FMA(float64(bpm128a-k6), 0.3, float64(float64(k5)*math.Float64frombits(0xBFA999999999999A)))
	s = fp.FMA(float64(tenkei+bpm128b), math.Float64frombits(0x3FB999999999999A), s)
	s = fp.FMA((float64(k3)-float64(k4))+comp2, math.Float64frombits(0x3FE3333333333333), s)
	if s > 1.0 {
		return 1
	}
	return 2
}

func genre12FinalJudge(genre, nb int, lowpeak, lp4 []float64) int {
	if genre != 2 || nb <= 95 {
		return genre
	}
	a, b := 8, nb-64
	lo, hi := a-1, b-2
	d8 := 0.0
	if hi-lo >= 0 {
		d8 = sum8(lowpeak[lo:hi+1]) / float64(hi-lo+1)
	}
	w27 := 4 * a
	w8 := 4*b - w27 - 1
	var n int
	if nb != 2 && w8 >= 0x31 {
		n = (w8 - 32) >> 2
	} else {
		if w8 < 4 {
			return genre
		}
		n = w8 >> 2
	}
	I := make([]int, max(n, 2))
	I[0], I[1] = a, b
	r1 := make([]float64, n)
	r3 := make([]float64, n)
	for k := 0; k < n-1; k++ {
		mx, idx := maxIdx1(lp4[w27+4*k : w27+4*k+4])
		den := mx
		if mx == 0 {
			den = k003
		}
		prev := I[k]
		I[k+1] = idx
		r3[k+1] = mx
		dd := idx - prev
		if dd < 0 {
			dd = -dd
		}
		if idx == prev {
			r1[k] = 1.0
		} else if (dd & 0xFFFD) == 1 {
			r1[k] = lp4[(w27-1+4*k)+prev] / den
		}
	}
	w24 := n >= 1 && sum8(r1)/float64(n) > math.Float64frombits(0x3FED1EB851EB851F)
	m := n - 4
	r4 := make([]float64, max(m, 0))
	if n >= 7 {
		for j := 2; j < m; j++ {
			fix003(r3, j)
			fix003(r3, j-1)
			x0, x1 := r3[j], r3[j-1]
			if x0 >= x1 {
				r4[j] = x0 / x1
			} else {
				r4[j] = x1 / x0
			}
		}
	}
	if m >= 3 {
		s := sum8(r4[2:m]) / float64(m-2)
		if s >= 1.5 && d8 >= math.Float64frombits(0x3FC999999999999A) && w24 {
			return 1
		}
	}
	return genre
}

func findSecurePoint(lp []float64, bp int) []int {
	n := len(lp)
	nb4 := max(sdiv(n, 4), 0)
	bars := make([]float64, nb4)
	diff := make([]float64, nb4)
	if n >= 8 {
		for k := 0; k < max(nb4-1, 1); k++ {
			s := bp - 1 + 4*k
			bars[k] = sum8(lp[s:s+4]) * 0.25
		}
		for k := 0; k < max(nb4-1, 1); k++ {
			diff[k] = bars[k+1] - bars[k]
		}
	}
	mx := firstMax(diff)
	I := make([]int, nb4)
	if n >= 12 {
		cnt := 0
		for k := 0; k < max(nb4, 3)-2; k++ {
			v := diff[k]
			if v > mx*0.6 && v > 0.15 {
				I[cnt] = k + 1
				cnt++
			}
		}
		for i := 0; i < cnt; i++ {
			j := I[i]
			hi, lo := bars[j]*1.3, bars[j]*0.7
			x1, x2 := bars[j+1], bars[j+2]
			if !(x1 <= hi && !(x1 < lo)) || !(x2 <= hi && !(x2 < lo)) {
				I[i] = 0
			}
		}
	}
	sort.SliceStable(I, func(a, b int) bool { return I[a] > I[b] })
	out := append([]int(nil), I...)
	for u := len(out) - 1; u >= 0; u-- {
		if out[u] == 0 && u != 0 {
			out = append(out[:u], out[u+1:]...)
		} else if out[u] != 0 {
			out[u]++
		}
	}
	sort.Ints(out)
	return out
}

var (
	tplL0 = tpl(0, 8)
	tplL1 = tpl(0, 6, 8)
	tplL2 = tpl(2, 6, 10, 14)
	tplL3 = tpl(0, 4, 8, 12)
	tplS3 = tpl(0, 8, 10)
)

func tpl(ones ...int) [16]uint8 {
	var t [16]uint8
	for _, i := range ones {
		t[i] = 1
	}
	return t
}

func eq16(v []uint8, t [16]uint8) bool {
	if len(v) < 16 {
		return false
	}
	for i := 0; i < 16; i++ {
		if v[i] != t[i] {
			return false
		}
	}
	return true
}

func detect4Kicks(pat []uint8, bpm float64, e []float64) (int, int, int, int) {
	n := len(e)
	if n == 0 {
		return 0, 0, 0, 0
	}
	mean := sum8(e) / float64(n)
	start := 1
	if n >= 17 {
		start = 17
	}
	for b := start; b < n-2; b++ {
		if e[b-1] > mean {
			start = b
			break
		}
	}
	w8 := cvt(float64(len(pat)) * 0.063)
	w16 := w8 - start
	ng := 8
	if w16 < 64 {
		if w16 < 0 {
			ng = (w16 + 7) >> 3
		} else {
			ng = w16 >> 3
		}
	}
	var a80, a60, a40, aS [8]int
	if w16 >= 1 && ng > 0 {
		for g := 0; g < ng; g++ {
			c23, c1, c0, cS := 0, 0, 0, 0
			for j := 0; j < 8; j++ {
				bar := start - 1 + 8*g + j
				if ((j+1)&0x7FFFFFFA) != 2 || bar < 1 {
					continue
				}
				o := (start*16 - 16) + 128*g + 16*j
				v := pat[min(o, len(pat)):min(o+16, len(pat))]
				if eq16(v, tplL2) || eq16(v, tplL3) {
					c23++
				}
				if eq16(v, tplL1) {
					c1++
				}
				if eq16(v, tplL0) {
					c0++
				}
				if eq16(v, tplS3) {
					cS++
				}
			}
			if c23 > 0 {
				a80[g] = 1
			}
			if c1 >= 1 {
				a60[g] = 1
			}
			if c0 >= 1 {
				a40[g] = 1
			}
			if cS >= 1 {
				aS[g] = 1
			}
		}
	}
	sum := func(a [8]int) int {
		s := 0
		for _, v := range a {
			s += v
		}
		return s
	}
	o3, o4, o5, o6 := 0, 0, 0, 0
	lim := 0
	if w16 > 63 {
		lim = 1
	}
	switch {
	case sum(a80) > 1:
		o3 = 1
	case sum(aS) > lim:
		o6 = 1
	case sum(a60) > lim && bpm < 165.0:
		o4 = 1
	case sum(a40) > lim:
		o5 = 1
	}
	return o3, o4, o5, o6
}
