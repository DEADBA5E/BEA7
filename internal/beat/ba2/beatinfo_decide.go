package ba2

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

// ! clang's 4x2-lane float64 reduction for 8 or more values, else sequential from 0.
func sum4x2(xs []float64) float64 {
	n := len(xs)
	if n < 8 {
		s := 0.0
		for _, v := range xs {
			s = s + v
		}
		return s
	}
	m := (n / 8) * 8
	var acc [4][2]float64
	for e := 0; e < m; e++ {
		acc[(e%8)/2][e%2] += xs[e]
	}
	var t [2]float64
	for l := range 2 {
		t[l] = ((acc[0][l] + acc[1][l]) + acc[2][l]) + acc[3][l]
	}
	s := t[0] + t[1]
	for e := m; e < n; e++ {
		s = s + xs[e]
	}
	return s
}

// ! Sum of squares with fused accumulation in the 4x2-lane order.
func sumsq4x2(xs []float64) float64 {
	n := len(xs)
	if n < 8 {
		s := 0.0
		for _, v := range xs {
			s = fp.FMA(v, v, s)
		}
		return s
	}
	m := (n / 8) * 8
	var acc [4][2]float64
	for e := 0; e < m; e++ {
		a := &acc[(e%8)/2][e%2]
		*a = fp.FMA(xs[e], xs[e], *a)
	}
	var t [2]float64
	for l := range 2 {
		t[l] = ((acc[0][l] + acc[1][l]) + acc[2][l]) + acc[3][l]
	}
	s := t[0] + t[1]
	for e := m; e < n; e++ {
		s = fp.FMA(xs[e], xs[e], s)
	}
	return s
}

// ! BeatInfoAnalyzer::judgeHendouDynamicPeak @1011ae2fc
func judgeHendouDynamicPeak(V []BeatInfo, sr int, bpm float32, total int, env []int16) bool {
	n := len(V)
	if n < 2 {
		return true
	}
	S := make([]float64, n)
	c := n - 1
	for i := 0; i < n-1; i++ {
		pos := int(V[i].Pos)
		if pos >= sr*900 {
			c = i
			break
		}
		val := -1.0
		if abs32(bpm) > fltEps && pos >= -3 {
			Lw := fcvt(float64(float64(sr)*7.5)/float64(bpm) + 0.5)
			st := fcvt(fp.FMA(float64(pos), 0.25, 0.5))
			en := st + Lw - 1
			if en <= cdiv(total, 4) && en <= sr*225 && env != nil {
				if Lw < 1 {
					val = 0.0
				} else {
					var s int64
					lo, hi := min(st, len(env)), min(st+Lw, len(env))
					for _, e := range env[lo:hi] {
						s += int64(e)
					}
					val = float64(s)
				}
			}
		}
		S[i] = val
		if i > 0 && val < 0 {
			c = i
			break
		}
	}
	if c == 0 {
		return true
	}
	mx, sum := 0.0, 0.0
	for _, v := range S[:c] {
		mx = fp.Fmaxnm(mx, v)
		sum = sum + v
	}
	mean := sum / float64(c)
	return float64(float64(n)*float64(mx*mean)) < 2.0e15
}

func win(x, C float64) bool {
	return (x > float64(C*0.485) && x < float64(C*0.515)) ||
		(x > float64(C*0.6466666666666666) && x < float64(C*0.6866666666666666)) ||
		(x > float64(C*1.455) && x < float64(C*1.52)) || (x > float64(C*1.94) && x < float64(C*2.06))
}

type Decision struct {
	Bpm1, Bpm2 float32
	Judge      int
	Mstab      float64
	Note       string
	Other      bool
	UsePath2   bool
	W10, W24   int
	W19        int
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ! 1011a7a34..1011acf90
func decide(B2 []BeatInfo, bpm1, bpm2 float32, sr int, judge bool) *Decision {
	N := len(B2)
	dec := &Decision{Bpm1: bpm1, Bpm2: bpm2, Judge: b2i(judge)}
	pos := make([]int, N)
	for i, b := range B2 {
		pos[i] = int(b.Pos)
	}

	t := make([]float64, N)
	K := 0
	if N > 2 {
		if N&1 != 0 {
			K = N - 1
		} else {
			K = N - 2
		}
	}
	for i := 0; i < N; i++ {
		if i < K {
			t[i] = float64(fp.Frinta(float64(float64(pos[i])*(1000.0/float64(sr)))) * 0.001)
		} else {
			t[i] = float64(fp.Frinta(float64(float64(float64(pos[i])*1000.0)*(1.0/float64(sr)))) * 0.001)
		}
	}
	T := 0
	if N > 21 {
		T = 20
	} else if N > 1 {
		T = N - 2
	}
	W := max(N, 16) - 17
	if N > 52 {
		W = 36
	}
	IV := make([]float64, N)
	for i := 0; i < N-1; i++ {
		IV[i] = fp.FMA(math.Abs(t[i+1]-t[i]), 1000.0, 0.5)
	}
	IV0 := append([]float64(nil), IV...)
	MA := make([]float64, N)
	n2 := N - T
	w25 := n2 - 1
	DD := make([]float64, max(w25, 0))
	for i := range DD {
		DD[i] = math.Abs(IV[i+1] - IV[i])
	}

	w24 := 0
	nr := 0
	var RS, RE [33]int
	var CM [34]float64
	if w25 > 0 {
		prev := false
		for i := 0; i < w25; i++ {
			hi := DD[i] > 11.0
			if hi {
				if !prev {
					RS[nr] = i
				}
				RE[nr] = i
			} else if prev {
				if nr > 30 {
					nr = 32
					break
				}
				nr++
			}
			prev = hi
		}
	}
	if nr >= 1 {

		norm := func(a, b, c, k int) {
			var sl []float64
			if b > a {
				sl = IV[a:b]
			}
			CM[k] = sum4x2(sl) / float64(c)
			if math.Abs(CM[k]) > dblEps {
				r := 1.0 / CM[k]
				for i := a; i < b; i++ {
					IV[i] = float64(IV[i] * r)
				}
			}
		}
		if RS[0] < 1 {
			CM[0] = IV[0]
		} else {
			norm(0, RS[0], RS[0], 0)
		}
		for i := RS[0]; i <= RE[0]; i++ {
			IV[i] = 1.0
		}
		prevE := RE[0]
		for k := 1; k < nr; k++ {
			s := RS[k]
			if s <= prevE+1 {
				CM[k] = IV[prevE+1]
			} else {
				norm(prevE+1, s, s-prevE-1, k)
			}
			prevE = RE[k]
			for i := s; i <= RE[k]; i++ {
				IV[i] = 1.0
			}
		}
		a := RE[nr-1] + 1
		if w25 <= a {
			CM[nr] = IV[a]
		} else {
			norm(a, w25, w25-RE[nr-1]-1, nr)
		}
		SD := make([]float32, nr+1)
		SL := make([]int, nr+1)
		SD[0] = float32(t[RS[0]] - t[1])
		SL[0] = RS[0] - 1
		for j := 0; j < nr-1; j++ {
			SL[j+1] = RS[j+1] - RE[j] - 1
			SD[j+1] = float32(t[RS[j+1]] - t[RE[j]+1])
		}
		SL[nr] = w25 - RE[nr-1] - 1
		SD[nr] = float32(t[w25] - t[RE[nr-1]+1])
		ref, best := 0, SL[0]
		for j := 1; j < nr; j++ {
			if SL[j] > best {
				best, ref = SL[j], j
			}
		}
		if SL[nr] > best {
			ref = nr
		}
		ref = max(ref, 0)
		Cref := CM[ref]

		fac := func(k int) float64 {
			if win(CM[k], Cref) {
				return Cref
			}
			return CM[k]
		}
		f := fac(0)
		for i := 0; i <= RE[0]; i++ {
			IV[i] = float64(IV[i] * f)
		}
		prevE = RE[0]
		for k := 1; k < nr; k++ {
			f = fac(k)
			for i := prevE + 1; i <= RE[k]; i++ {
				IV[i] = float64(IV[i] * f)
			}
			prevE = RE[k]
		}
		f = fac(nr)
		for i := RE[nr-1] + 1; i < w25; i++ {
			IV[i] = float64(IV[i] * f)
		}

		tot := t[w25]
		inv := math.Inf(1)
		if tot != 0 {
			inv = 1.0 / tot
		}
		SB := make([]float32, nr+1)
		SBR := make([]int, nr+1)
		SE := make([]float32, nr+1)
		SS := make([]float32, nr+1)
		for j := 0; j <= nr; j++ {
			c := float32(CM[j])
			var sb float32
			var sbr int
			if abs32(c) <= fltEps {
				sb, sbr = 120.0, 120
			} else {
				sb = float32(60000.0) / c
				sbr = fcvtas(float64(sb))
			}
			SB[j], SBR[j] = sb, sbr
			SE[j] = abs32(sb - float32(sbr))
			if math.Abs(tot) > dblEps {
				SS[j] = float32(float64(SD[j]) * inv)
			} else {
				SS[j] = 0.5
			}
		}
		maxE, maxS := SE[0], SS[0]
		for j := 1; j <= nr; j++ {
			maxE = fp.Fmaxnm32(maxE, SE[j])
			maxS = fp.Fmaxnm32(maxS, SS[j])
		}
		minS := float32(1.0)
		for j := 0; j <= nr; j++ {
			if SL[j] >= 17 && SS[j] < minS {
				minS = SS[j]
			}
		}
		distinct := false
		for i := 0; i < nr; i++ {
			for j := i + 1; j <= nr; j++ {
				if SL[i] >= 17 && SS[i] > 0.075 && SL[j] >= 17 && SS[j] > 0.075 && SBR[i] != SBR[j] {
					distinct = true
				}
			}
		}
		w24 = b2i(maxE < 0.2 && maxS < 0.65 && minS > 0.075 && maxS-minS < 0.55 && distinct)
	}
	dec.W24 = w24

	d8 := float64(bpm2)
	d13 := 60.0 / d8
	M := N - W - 1
	for i := 0; i < max(M, 0); i++ {
		cnt := N - i - 1
		if i+16 < N {
			cnt = 16
		}
		if cnt >= 1 {
			s := 0.0
			for j := 0; j < cnt; j++ {
				s = s + IV[i+j]
			}
			MA[i] = s / float64(cnt)
		}
	}
	minLen := min(N, 37)
	Lr := max(w25, 1)
	var mean float64
	haveMean := false
	for _, thr := range [3]float64{11.0, 20.0, 30.0} {
		if n2 <= 1 {
			if thr == 30.0 {
				mean, haveMean = float64(d13*1000.0), true
				break
			}
			continue
		}
		bestlen, bestsum := 0, 0.0
		run, s := 0, 0.0
		for j := 0; j < Lr; j++ {
			if !(DD[j] > thr) {
				s = IV[j] + s
				run++
			} else {
				if run >= minLen && run > bestlen {
					bestlen, bestsum = run, s
				}
				run, s = 0, 0.0
			}
		}
		if run >= minLen && run > bestlen {
			bestlen, bestsum = run, s
		}
		if bestlen != 0 {
			mean, haveMean = bestsum/float64(bestlen), true
			break
		}
	}
	if !haveMean {
		a := make([]float64, max(w25, 0))
		copy(a, IV[:min(max(w25, 0), len(IV))])
		if n2 >= 3 {
			for i := range a {
				for j := i + 1; j < len(a); j++ {
					if a[i] < a[j] {
						a[i], a[j] = a[j], a[i]
					}
				}
			}
		}
		h := w25 / 2
		if w25&1 != 0 && w25 > 0 {
			mean = a[h]
		} else {
			mean = float64((a[pyIdx(h-1, len(a))] + a[pyIdx(h, len(a))]) * 0.5)
		}
	}
	mstab := mean
	dec.Mstab = mstab
	var mad float64
	if M >= 1 {
		dev := make([]float64, M)
		for i := range dev {
			dev[i] = math.Abs(MA[i] - mstab)
		}
		S := sum4x2(dev)
		den := (float64(N) - float64(W)) + -1.0
		mad = S / den
		inv := 1.0 / mstab
		cnt, Sin := 0, 0.0
		for i := 0; i < M; i++ {
			x := MA[i]
			if math.Abs(x) <= dblEps {
				Sin += dev[i]
				cnt++
			} else {
				var r float64
				if mstab/x < 1.0 {
					r = float64(x * inv)
				} else {
					r = mstab / x
				}
				if r < 1.05 {
					Sin += dev[i]
					cnt++
				}
			}
		}
		pct := float64(float64(cnt)*100.0) / den
		if cnt != 0 && pct > 70.0 {
			mad = Sin / float64(cnt)
		}
	}
	lsum, run := 0, 0
	if n2 > 1 {
		for j := 0; j < Lr; j++ {
			if j < len(DD) && DD[j] > 11.0 {
				if run > 23 {
					lsum += run
				}
				run = 0
			} else {
				run++
			}
		}
	}
	r := float64(lsum) / float64(N)
	w10 := b2i((mad >= 2.25 && r <= 0.19) || (mad > 1.56 && r < 0.057))
	dec.W10 = w10

	s9 := fp.Frinta32(bpm2)
	s8 := s9
	if float64(float64(s9)*1.0005) < float64(bpm2) || float64(float64(s9)*0.9995) > float64(bpm2) {
		s8 = bpm2
	}
	sb := 60000.0 / mstab
	b := float64(s8)
	switch {
	case float64(b*1.98) <= sb && sb <= float64(b*2.02):
		if !(s8 > 90.0) {
			s8 = s8 + s8
		}
	case float64(b*0.495) <= sb && sb <= float64(b*0.505):
		if !(s8 < 140.0) {
			s8 = s8 * 0.5
		}
	case float64(b*0.8) <= sb && sb <= float64(b*1.25):
	case sb < 70.0:
		s8 = float32(sb) + float32(sb)
	default:
		s8 = float32(sb)
		if sb > 180.0 {
			s8 = s8 * 0.5
			dec.Other = true
		}
	}
	if (w10|dec.Judge|w24)&1 != 0 {
		dec.UsePath2 = true
		dec.Note = "fast"
		return dec
	}
	w19, nb1, nb2 := slowPath(pos, t, IV0, mstab, s8, s9, bpm1, bpm2, d13, sr, N)
	dec.W19 = w19
	dec.Bpm1, dec.Bpm2 = nb1, nb2
	dec.UsePath2 = w19 != 0
	return dec
}

func runs(E []float64, N int, thr float64) ([128]int, [128]int) {
	var S, Ee [128]int
	i, k := 0, 0
	if N >= 3 {
		for {
			if math.Abs(E[i]) > thr && math.Abs(E[i+1]) > thr {
				S[k] = i + 2
				var f int
				if i+1 >= N-2 {
					f = i + 1
				} else {
					f = i + 2
					for math.Abs(E[f]) > thr && f < N-2 {
						f++
					}
				}
				Ee[k] = f + 1
				k++
				i = f + 1
			} else {
				i++
			}
			if i >= N-2 || k >= 128 {
				break
			}
		}
	}
	return S, Ee
}

func classify(mb, spb float64) (float64, bool) {
	t := fp.Frintz(mb)
	f := mb - t
	if -0.1 < f && f < 0.1 {
		return float64(t * spb), true
	}
	if f > 0.9 {
		return fp.FMA(t, spb, spb), true
	}
	if f < -0.9 {
		return fp.FMA(t, spb, -spb), true
	}
	for _, w := range [6][3]float64{{0.4, 0.6, 0.5}, {-0.6, -0.4, -0.5}, {0.15, 0.35, 0.25},
		{-0.35, -0.15, -0.25}, {0.65, 0.85, 0.75}, {-0.85, -0.65, -0.75}} {
		if w[0] < f && f < w[1] {
			return float64((t + w[2]) * spb), true
		}
	}
	return 0, false
}

func sumInts(xs []int) int {
	s := 0
	for _, v := range xs {
		s += v
	}
	return s
}

func minInts(xs []int) int {
	if len(xs) == 0 {
		panic("ba2: min() arg is an empty sequence")
	}
	m := xs[0]
	for _, v := range xs[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func absF(xs []float64) []float64 {
	o := make([]float64, len(xs))
	for i, v := range xs {
		o[i] = math.Abs(v)
	}
	return o
}

// ! 1011a97ec..1011ace94
func slowPath(pos []int, t, IV0 []float64, mstab float64, s8, s9, bpm1, bpm2 float32, d13 float64,
	sr, N int) (int, float32, float32) {
	E := make([]float64, N)
	for i := 0; i < N-1; i++ {
		E[i] = IV0[i] - mstab
	}
	spb := float64(float64(sr)*60.0) / float64(s8)
	S, Ee := runs(E, N, 10.0)
	dN := float64(N)

	lo5 := fcvt(float64(dN*0.05) + 0.5)
	hi80 := fcvt(float64(dN*0.8) + 0.5)
	if hi80-lo5 < 65 {
		return 1, bpm1, bpm2
	}
	Kp := 0
	for k := 0; k < 128; k++ {
		if S[k] == 0 || S[k] > hi80 {
			Kp = k
			break
		}
	}
	Lb, Ub := []int{lo5}, []int{}
	for k := 0; k < Kp; k++ {
		Ub = append(Ub, S[k]-2)
		Lb = append(Lb, Ee[k]+2)
	}
	Ub = append(Ub, hi80)
	for j := 0; j < len(Lb); {
		if Lb[j] > Ub[j] {
			Lb = append(Lb[:j], Lb[j+1:]...)
			Ub = append(Ub[:j], Ub[j+1:]...)
		} else {
			j++
		}
	}
	nseg := len(Lb) - 1
	if nseg < 0 {
		return 1, bpm1, bpm2
	}
	Z := make([]int, len(Lb))
	for j := range Lb {
		Z[j] = Ub[j] - Lb[j] + 1
	}
	nD := sumInts(Z)
	if nD <= 0 {
		return 1, bpm1, bpm2
	}
	g := func(i int) int { return fcvt(fp.FMA(spb, float64(i), 0.5)) }
	D := make([]int, nD)
	if Z[0] >= 1 {
		p0 := pos[Lb[0]]
		gl := g(Lb[0])
		for i := 1; i < Z[0]; i++ {
			D[i] = (pos[Lb[0]+i] + gl) - (p0 + g(Lb[0]+i))
		}
		w := Z[0]
		for jj := 1; jj <= nseg; jj++ {
			if Z[jj] < 1 {
				continue
			}
			D[w] = D[w-1]
			base := D[w-1] - pos[Lb[jj]] + g(Lb[jj])
			for i := 1; i < Z[jj]; i++ {
				D[w+i] = base + pos[Lb[jj]+i] - g(Lb[jj]+i)
			}
			w += Z[jj]
		}
	}

	n := float64(nD)
	var sx, sxx, sxy int
	for i := 0; i < nD; i++ {
		sx += i
		sxx += i * i
		sxy += D[i] * i
	}
	Sx, Sy, Sxx, Sxy := float64(sx), float64(sumInts(D)), float64(sxx), float64(sxy)
	mx := Sx / n
	a := float64(mx * n)
	bq := float64(a * mx)
	if math.Abs(Sxx-bq) > dblEps {
		my := Sy / n
		slope := fp.FMA(-a, my, Sxy) / (Sxx - bq)
		for i := 0; i < nD; i++ {
			D[i] -= fcvtas(fp.FMA(float64(i)-mx, slope, my))
		}
		if math.Abs(spb-slope) > dblEps {
			cand := spb - slope
			srd := float64(sr)
			d5 := float64(srd * 60.0)
			ds := slope / srd
			var c2, c1 float32
			if math.Abs(d13-ds) > dblEps {
				c2 = float32(60.0 / (d13 - ds))
			}
			d7 := 60.0 / float64(bpm1)
			if math.Abs(d7-ds) > dblEps {
				c1 = float32(60.0 / (d7 - ds))
			}
			bA := d5 / spb
			bB := d5 / cand
			if fp.Frinta(bA) == fp.Frinta(bB) && math.Abs(bA-fp.Frinta(bA)) > math.Abs(bB-fp.Frinta(bB)) {
				spb = cand
			}
			rc2 := fp.Frinta32(c2)
			if rc2 == s9 {
				if !(abs32(bpm2-s9) <= abs32(c2-rc2)) {
					bpm2 = c2
				}
			}
			rb1, rc1 := fp.Frinta32(bpm1), fp.Frinta32(c1)
			if rb1 == rc1 && abs32(bpm1-rb1) > abs32(c1-rc1) {
				bpm1 = c1
			}
			x := float64(srd*600.0) / spb
			r := fp.Frinta(x)
			if float64(r*0.999) <= x && x <= float64(r*1.001) {
				spb = float64(srd*600.0) / r
			}
			snap := func(v float32) float32 {
				r := fp.Frinta32(v * 10.0)
				if r*float32(0.0999) <= v && v <= r*float32(0.1001) {
					return r * float32(0.1)
				}
				return v
			}
			bpm2 = snap(bpm2)
			bpm1 = snap(bpm1)
		}
	}

	if nD < 2 {
		return 1, bpm1, bpm2
	}
	AD := make([]int, nD-1)
	for i := range AD {
		AD[i] = absInt(D[i+1] - D[i])
	}
	m0 := minInts(AD)
	var J []int
	for i := range AD {
		AD[i] -= m0
		if float64(AD[i]) > float64(spb*0.0625) {
			J = append(J, i)
		}
	}
	for k := 0; k < len(J)-1; {
		gap := J[k+1] - J[k]
		if gap > 19 {
			k++
			continue
		}
		D = append(D[:J[k]+1], D[J[k+1]+1:]...)
		nD -= gap
		D = D[:nD]
		nj := append([]int(nil), J[:k]...)
		for _, v := range J[k+1:] {
			nj = append(nj, v-gap)
		}
		J = nj
	}
	nJ := len(J)
	var mn int
	if nJ == 0 {
		if nD < 3 {
			mn = D[0]
		} else {
			mn = minInts(D[0 : nD-1])
		}
	} else {
		if J[0] < 7 {
			mn = D[0]
		} else {
			mn = minInts(D[0 : J[0]-5])
		}
		for m := 0; m < nJ-1; m++ {
			if J[m]+5 < J[m+1]-5 {
				mn = min(mn, D[m])
			}
		}
		if J[nJ-1]+5 < nD-1 {
			mn = min(mn, minInts(D[J[nJ-1]+5:nD-1]))
		}
	}
	D = D[:nD]
	for i := range D {
		D[i] -= mn
	}
	if nD-nJ <= 1 {
		return 1, bpm1, bpm2
	}
	var Pv, Qv []int
	emit := func(lo, hi int, mb float64) {
		c, ok := classify(mb, spb)
		for i := lo; i < hi; i++ {
			if ok {
				Pv = append(Pv, fcvt(float64(D[i])+(0.5-c)))
				Qv = append(Qv, fcvt(math.Abs(float64(D[i])-c)+0.5))
			} else {
				Pv = append(Pv, D[i])
				Qv = append(Qv, D[i])
			}
		}
	}
	if nJ == 0 {
		emit(0, nD-1, float64(sumInts(D[0:nD-1]))/float64(spb*float64(nD-1)))
	} else {
		if J[0] >= 6 {
			c := J[0] - 5
			emit(0, c, float64(sumInts(D[0:c]))/float64(spb*float64(c)))
		}
		for m := 1; m < nJ; m++ {
			lo, hi := J[m-1]+5, J[m]-5
			if hi > lo {
				emit(lo, hi, float64(float64(sumInts(D[lo:hi]))/float64(hi-lo))*(1.0/spb))
			}
		}
		lo, hi := J[nJ-1]+5, nD-1
		if hi > lo {
			emit(lo, hi, float64(sumInts(D[lo:hi]))/float64(spb*float64(hi-lo)))
		}
	}

	nP := nD - 1
	for len(Pv) < nP {
		Pv = append(Pv, 0)
	}
	for len(Qv) < nP {
		Qv = append(Qv, 0)
	}
	if nP < 64 {
		return 1, bpm1, bpm2
	}
	nm := nP - 31
	MP := make([]float64, nm)
	MQ := make([]float64, nm)
	for k := 0; k < nm; k++ {
		sp, sq := 0.0, 0.0
		for _, v := range Pv[k : k+32] {
			sp = sp + float64(v)
		}
		for _, v := range Qv[k : k+32] {
			sq = sq + float64(v)
		}
		MP[k] = float64(sp * 0.03125)
		MQ[k] = float64(sq * 0.03125)
	}
	mq := MQ[0]
	for _, v := range MQ[1:] {
		if v < mq {
			mq = v
		}
	}
	rngQ := 0.0
	for k := range MQ {
		MQ[k] = MQ[k] - mq
		if k == 0 {
			rngQ = MQ[0]
		} else if MQ[k] > rngQ {
			rngQ = MQ[k]
		}
	}
	if !(rngQ > 0.0) {
		rngQ = 0.0
	}
	n1 := nP - 47
	E1 := make([]float64, n1)
	E2 := make([]float64, n1)
	for k := 0; k < n1; k++ {
		E1[k] = MP[k+16] - MP[k]
		E2[k] = MQ[k+16] - MQ[k]
	}
	s1 := sum4x2(E1)
	a2 := sum4x2(absF(E2))
	mE1 := s1 / float64(n1)
	dv := make([]float64, n1)
	for k := range E1 {
		dv[k] = E1[k] - mE1
	}
	v1 := sumsq4x2(dv)
	n3 := nP - 63
	d3 := make([]float64, n3)
	for k := 0; k < n3; k++ {
		d3[k] = math.Abs(E2[k+16] - E2[k])
	}
	a3 := sum4x2(d3)
	fn1, fn3 := float64(n1), float64(n3)
	w19 := b2i(float64(rngQ*dN) > float64(float64(spb*0.13)*float64(nm)) &&
		float64(a2*dN)/fn1 > float64(fn1*380.0) &&
		float64(a3*dN)/fn3 > float64(fn3*130.0) &&
		float64(v1*dN)/fn1 > float64(float64(spb*6.4)*fn1))
	return w19, bpm1, bpm2
}
