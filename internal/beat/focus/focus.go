package focus

import (
	"math"
	"runtime"
	"slices"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
	"github.com/cockroachdb/errors"
)

type BeatInfo struct {
	B14      uint8
	I10      int32
	I4       int32
	Interval float32
	NumBar   int32
	Pos      int32
}

type BABeatInfo struct {
	Bpm, NumBar, Pos int32
}

type Result struct {
	Beats []BeatInfo
	Bpm   float32
	Err   error
	Flag  bool
	Valid bool
}

func (r Result) BpmX100() int32 { return fp.Fcvtzs32(float64(fp.FMA32(r.Bpm, 100, 0.5))) }

func (r Result) BaBeats() []BABeatInfo {
	out := make([]BABeatInfo, len(r.Beats))
	for i, b := range r.Beats {
		q := float32(math.Inf(1))
		if b.Interval != 0 {
			q = float32(6000000.0) / b.Interval
		}
		out[i] = BABeatInfo{Bpm: fp.Fcvtzs32(float64(q + 0.5)), NumBar: b.NumBar, Pos: b.Pos}
	}
	return out
}

var (
	ErrIndex     = errors.New("focus: out-of-range read (the binary reads past a vector)")
	ErrNeedUBA   = errors.New("focus: UnitBeatAdjust required")
	ErrPathB     = errors.New("focus: analyzeFocus path B (hendou or non-4/4) not implemented")
	ErrScanHang  = errors.New("focus: bpmAdjust scan does not terminate (binary would hang)")
	ErrTailShort = errors.New("focus: tail with fewer than 14 beats (the binary reads past the numBar vector)")
)

type raised struct{ err error }

func raise(err error) { panic(raised{err}) }

type Options struct {
	Hendou        bool
	NoB           bool
	StopAfterGrid bool

	Varied bool
}

func AnalyzeFocus(ml []BABeatInfo, legacyBpmX100, legacyBeatNum, mlBpm int32, sr, total, offset int32, u *uba.UnitBeatAdjust) Result {
	return AnalyzeFocusOpts(ml, legacyBpmX100, legacyBeatNum, mlBpm, sr, total, offset, u, Options{})
}

func AnalyzeFocusOpts(ml []BABeatInfo, legacyBpmX100, legacyBeatNum, mlBpm int32, sr, total, offset int32, u *uba.UnitBeatAdjust, o Options) (res Result) {
	if err := protect(func() { res = analyzeFocus(ml, legacyBpmX100, legacyBeatNum, mlBpm, sr, total, offset, u, o) }); err != nil {
		return Result{Err: err}
	}
	return res
}

func protect(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			switch e := r.(type) {
			case raised:
				err = e.err
			case runtime.Error:
				err = errors.Wrapf(ErrIndex, "%v", e)
			default:
				panic(r)
			}
		}
	}()
	f()
	return nil
}

func pyi(i, n int) int {
	if i < 0 {
		return i + n
	}
	return i
}

func cmod4(x int) int { return x % 4 }

func absI64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// ! 2-lane faddp sum at 10117e6b8
func vecPairSum(vals []float64, n int) float64 {
	var s float64
	k := 0
	if n >= 2 {
		var l0, l1 float64
		k = n & 0x7FFFFFFE
		for j := 0; j < k; j += 2 {
			l0 = vals[j] + l0
			l1 = vals[j+1] + l1
		}
		s = l0 + l1
	}
	for j := k; j < n; j++ {
		s = vals[j] + s
	}
	return s
}

// ! 10117ef50 / 10117f070
func segments(e []float64, n int, thr float64) (S, E [128]int, ran bool) {
	if n < 3 {
		return S, E, false
	}
	n2 := n - 2
	i, k := 0, 0
	for {
		j1 := i + 1
		if e[i] > thr && e[i+1] > thr {
			S[k] = i + 2
			var x14 int
			if j1 >= n2 {
				x14 = j1
			} else {
				x13 := j1
				for {
					x14 = x13 + 1
					cont := e[x13+1] > thr && x14 < n2
					x13 = x14
					if !cont {
						break
					}
				}
			}
			E[k] = x14 + 1
			k++
			i = x14 + 1
			if i >= n2 {
				break
			}
		} else {
			i = j1
			if i >= n2 {
				break
			}
		}
		if k >= 128 {
			break
		}
	}
	return S, E, true
}

func firstZero(arr *[128]int, start int) int {
	for k := start; k < 128; k++ {
		if arr[k] == 0 {
			return k
		}
	}
	return -1
}

func halfBeatFlag(S, E *[128]int, count, firstMid int, beats []BeatInfo, invSpb float64) bool {
	if count == 0 {
		return false
	}
	mid := make([]int, count)
	mid[0] = firstMid / 2
	for k := 1; k < count; k++ {
		mid[k] = (S[k] + E[k-1]) / 2
	}
	posN, negN := 0, 0
	nb := len(beats)
	for i := 0; i < count-1; i++ {
		for j := i + 1; j < count; j++ {
			dlt := beats[pyi(mid[i], nb)].Pos - beats[pyi(mid[j], nb)].Pos
			x := math.Abs(float64(dlt) * invSpb)
			fr := x - fp.Frintz(x)
			if fr < 0.6 && fr > 0.4 {
				posN++
			} else {
				negN++
			}
		}
	}
	return float64(float64(posN+negN)*0.25) < float64(posN)
}

func analyzeFocus(ml []BABeatInfo, legacyBpmX100, legacyBeatNum, mlBpm int32, sr, total, offset int32, u *uba.UnitBeatAdjust, o Options) Result {
	n := len(ml)

	if legacyBeatNum == 0 || legacyBpmX100 == 0 || n == 0 || mlBpm == 0 {
		return Result{}
	}
	if sr == 0 || o.NoB {
		return Result{}
	}
	outFlag := false
	mx := int32(0)
	if ml[0].NumBar > 0 {
		mx = ml[0].NumBar
	}
	for _, b := range ml[1:min(n, 4)] {
		if !(mx > b.NumBar) {
			mx = b.NumBar
		}
	}

	bpm := float32(legacyBpmX100) * float32(0.01)

	beats := make([]BeatInfo, 0, n)
	s8 := float32(0)
	for _, b := range ml {
		if b.Bpm != 0 {
			s8 = float32(6000000.0 / float64(b.Bpm))
		}
		beats = append(beats, BeatInfo{I10: -1, Interval: s8, NumBar: b.NumBar, Pos: b.Pos})
	}
	lastPos, lastNb := ml[n-1].Pos, ml[n-1].NumBar
	if o.Hendou || mx != 4 {
		raise(ErrPathB)
	}
	srd := float64(sr)

	invSr := 1.0 / srd
	t := make([]float64, n)
	for i, b := range ml {
		t[i] = fp.Frinta(float64(b.Pos)*1000.0*invSr) * 0.001
	}

	d := make([]float64, n)
	for i := 0; i < n-1; i++ {
		d[i] = fp.Frintz(fp.FMA(t[i+1]-t[i], 1000.0, 0.5))
	}

	m := min(n, 37)
	var cnt int
	switch {
	case n > 21:
		cnt = n - 21
	case n > 1:
		cnt = 1
	default:
		cnt = n - 1
	}
	dd := make([]float64, max(cnt, 0))
	for j := range dd {
		dd[j] = math.Abs(d[j+1] - d[j])
	}
	runPass := func(thr float64) (bool, float64, int, int, int) {
		run, s, start := 0, 0.0, -1
		for j := 0; j < cnt; j++ {
			if dd[j] <= thr {
				s = d[j] + s
				run++
				if start < 0 {
					start = j
				}
			} else {
				if run >= m {
					return true, s, run, start, j - 1
				}
				run, s, start = 0, 0.0, -1
			}
		}
		return false, 0, 0, -1, -1
	}
	var (
		found            bool
		s                float64
		run, start, end_ int
	)
	for _, thr := range []float64{11.0, 20.0, 30.0} {
		found, s, run, start, end_ = runPass(thr)
		if found {
			if start < 0 {
				end_ = -1
			}
			break
		}
	}
	if !found {
		w := max(m, 1)
		s = vecPairSum(d, w)
		run, start, end_ = m, 0, m-1
	}
	runStart := max(start, 0)
	runEnd := max(end_, 0)
	var mean float64
	if run == 0 {
		tmp := slices.Clone(d[:n-1])
		slices.SortFunc(tmp, func(a, b float64) int {
			switch {
			case a > b:
				return -1
			case a < b:
				return 1
			}
			return 0
		})
		k := n - 1
		if k&1 != 0 {
			mean = tmp[k/2]
		} else {
			mean = (tmp[k/2] + tmp[k/2-1]) * 0.5
		}
	} else {
		mean = s / float64(run)
	}

	s9 := bpm
	d0 := float64(s9)
	r1 := fp.Frinta32(s9)
	d2 := float64(r1)
	if float64(d2*0.9995) <= d0 && !(float64(d2*1.0005) < d0) {
		bpm, d0, s9 = r1, d2, r1
	}
	M := 60000.0 / mean
	switch {
	case M >= float64(d0*1.98) && M <= float64(d0*2.02):
		if !(s9 > 90) {
			s9 = s9 + s9
			bpm = s9
		}
	case M >= float64(d0*0.495) && M <= float64(d0*0.505):
		if !(s9 < 140) {
			s9 = s9 * 0.5
			bpm = s9
		}
	case M >= float64(d0*0.8) && M <= float64(d0*1.25):
	case M >= 70.0:
		s9 = float32(M)
		if M > 180.0 {
			s9 = s9 * 0.5
			outFlag = true
		}
		bpm = s9
	default:
		s0 := float32(M)
		s9 = s0 + s0
		bpm = s9
	}

	e := make([]float64, n)
	if n >= 2 {
		for i := 0; i < n-1; i++ {
			e[i] = math.Abs(d[i] - mean)
		}
		e[n-1] = e[n-2]
	}
	ms := make([]float64, n)
	for i, x := range t {
		ms[i] = x * 1000.0
	}
	spb := float64(srd*60.0) / float64(bpm)

	A, B, ran := segments(e, n, 10.0)
	cov := 0
	for k := 0; k < 128; k++ {
		if A[k] <= 0 {
			break
		}
		cov = cov - A[k] + B[k] + 1
	}
	use10 := float64(cov)/float64(n) >= 0.5
	var C, D [128]int
	if !use10 && ran {
		C, D, _ = segments(e, n, 20.0)
	}
	S_, E_ := &C, &D
	if use10 {
		S_, E_ = &A, &B
	}

	invMean := 1.0 / mean
	P := []float64{t[0]}
	var Elen, Fcnt [128]int
	for k := 0; k < 128; k++ {
		Ck := S_[k]
		if Ck <= 0 {
			break
		}
		Dk := E_[k]
		lo := ms[0]
		if Ck != 1 {
			lo = ms[Ck-2]
		}
		var F int
		var step float64
		if Dk < n {
			diff := ms[Dk] - lo
			nb := int(fp.Fcvtas32(diff * invMean))
			if nb != 0 {
				F, step = nb-1, diff/float64(nb)
			} else {
				F, step = -1, mean
			}
		} else {
			diff := ms[n-1] - lo
			F, step = int(fp.Fcvtas32(diff*invMean)), mean
		}
		Elen[k] = Dk - Ck + 1
		Fcnt[k] = F
		if k > 0 {
			for idx := E_[k-1] + 1; idx < Ck-1; idx++ {
				P = append(P, t[idx])
			}
		} else {
			if Ck == 1 {
				if F >= 1 && Dk < n-1 {
					P = append(P, t[Dk])
				}
				continue
			}
			if Ck >= 3 {
				for idx := 1; idx < Ck-1; idx++ {
					P = append(P, t[idx])
				}
			}
		}
		if F <= 0 {
			continue
		}
		if Ck != 1 {
			base := ms[Ck-2]
			for r := 1; r <= F; r++ {
				P = append(P, fp.Frinta(fp.FMA(step, float64(r), base))*0.001)
			}
		}
		if Dk < n-1 {
			P = append(P, t[Dk])
		}
	}
	var130 := 0
	if S_[0] == 0 {
		P = append(P, t[1:n]...)
	} else {
		j := 0
		for j < 127 && S_[j+1] > 0 {
			j++
		}
		Dl := E_[j]
		if Dl < n && Dl+1 < n {
			P = append(P, t[Dl+1:n]...)
		}
		if !use10 {
			var130 = C[0]
		}
	}
	p := len(P)

	if p > n {
		for range p - n {
			beats = append(beats, BeatInfo{I10: -1, Interval: s8, NumBar: lastNb, Pos: lastPos})
		}
	} else if p < n {
		beats = beats[:p]
	}
	cntb := len(beats)

	w24 := max(firstZero(&A, 0), 0)
	w26 := 0
	if var130 != 0 {
		z := firstZero(&C, 1)
		if z >= 0 && z < 128 {
			w26 = z
		}
	}
	invSpb := 1.0 / spb

	// ! Half-beat votes index beats by segment midpoints, which can lie past the resized vector; the binary reads the stale ML beats the shrinking resize leaves in its buffer (03-focus §A12).
	hb := beats
	if len(hb) < n {
		hb = beats[:n]
	}
	flag10 := w24 != 0 && halfBeatFlag(&A, &B, w24, A[0], hb, invSpb)
	flag20 := w26 != 0 && halfBeatFlag(&C, &D, w26, var130, hb, invSpb)
	var w20, winHi, winLo int
	var w28, w23 int32
	if flag10 || flag20 {

		if u == nil {
			raise(ErrNeedUBA)
		}
		low := make([]float64, cntb)
		for i := 0; i < cntb-1; i++ {
			v := u.CalcLowInteg(bpm, beats[i].Pos+offset)
			low[i] = v
			if i != 0 && v < 0.0 {
				low[i] = low[i-1]
			}
		}
		mxl := 0.0
		for i := 0; i < cntb-1; i++ {
			mxl = fp.Fmaxnm(mxl, low[i])
		}
		if math.Abs(mxl) > 2.220446049250313e-16 && cntb > 1 {
			rcp := 1.0 / mxl
			for i := 0; i < cntb-1; i++ {
				low[i] = low[i] * rcp
			}
		}
		w20 = 0
		if cntb >= 2 {
			df := make([]float64, cntb)
			for i := 1; i < cntb-1; i++ {
				df[i] = math.Abs(low[i] - low[i-1])
			}
			for i := 0; i < cntb-1; i++ {
				if low[i] > 0.6 || (i != 0 && low[i] > 0.2 && df[i] > 0.1) {
					w20 = i
					break
				}
			}
		}
		w28 = beats[w20].Pos
		w23 = beats[w20].NumBar
		w11, w10 := 0, 0
		for k := 0; k < max(w26-1, 0); k++ {
			if D[k] > w20 || C[k+1] < w20 {
				continue
			}
			w10, w11 = D[k], C[k+1]
			break
		}
		for k := 0; k < max(w24-1, 0); k++ {
			if B[k] > w20 || A[k+1] < w20 {
				continue
			}
			w10, w11 = B[k], A[k+1]
			break
		}
		last := cntb - 1
		var w12, w13 int
		if var130 >= w20 {
			w12, w13 = var130, 0
		} else {
			w12, w13 = w11, w10
			if w26 != 0 {
				Dl := D[w26-1]
				if !(Dl > w20) {
					w12, w13 = last, Dl
				}
			}
		}
		var w8, w10b int
		if A[0] >= w20 {
			w8, w10b = A[0], 0
		} else {
			w8, w10b = w12, w13
			if w24 != 0 {
				Bl := B[w24-1]
				if !(Bl > w20) {
					w8, w10b = last, Bl
				}
			}
		}
		if (w10b | w8) != 0 {
			winHi, winLo = w8, w10b
		} else {
			if w20+16 < cntb {
				winHi = w20 + 16
			} else {
				winHi = last
			}
			winLo = w20
		}
	} else {
		w20 = 0
		w28 = beats[runStart].Pos
		w23 = beats[runStart].NumBar
	}

	if p >= 2 {
		kv := p &^ 1
		f1 := srd * 0.001
		for i := 0; i < kv; i++ {
			beats[i].Pos = fp.Fcvtzs32(fp.Frinta(P[i]*1000.0) * f1)
			beats[i].I4 = 0
		}
		for i := kv; i < p; i++ {
			beats[i].Pos = fp.Fcvtzs32(fp.Frinta(P[i]*1000.0) * 0.001 * srd)
			beats[i].I4 = 0
		}
	} else if p == 1 {
		beats[0].Pos = fp.Fcvtzs32(fp.Frinta(P[0]*1000.0) * 0.001 * srd)
		beats[0].I4 = 0
	}
	near := 0
	if cntb-1 > 0 {
		dist := func(q int32) int64 { return absI64(int64(q - w28)) }
		d_0, d_1 := dist(beats[0].Pos), dist(beats[1].Pos)
		if d_0 > d_1 {
			cur := d_1
			near = cntb - 1
			for x10 := 0; x10 < cntb-2; x10++ {
				dn := dist(beats[x10+2].Pos)
				if cur > dn {
					cur = dn
				} else {
					near = x10 + 1
					break
				}
			}
		}
	}
	nb0 := int(w23) - 1 - (near & 3)
	nbase := nb0
	if nb0 < 0 {
		nbase = nb0 + 4
	}
	for i := range beats {
		beats[i].NumBar = int32(cmod4(nbase+i) + 1)
	}
	for i := 0; i < cntb-1; i++ {
		beats[i].Interval = float32(float64(float64(int64(beats[i+1].Pos)-int64(beats[i].Pos))*1000.0) / srd)
	}
	if cntb >= 2 {
		beats[cntb-1].Interval = beats[cntb-2].Interval
	}
	bpos := func(i int) float64 { return float64(beats[pyi(i, len(beats))].Pos) }

	d8 := 0.0
	if !(flag10 || flag20) {
		shift := 0
		if var130 >= 1 {
			k := 0
			for {
				if runStart >= D[k] {
					shift = shift + Fcnt[k] - Elen[k]
				}
				if k == 127 || !(C[k+1] > 0) {
					break
				}
				k++
			}
		}
		winLo = shift + runStart
		winHi = shift + runEnd
		sMid := winHi + winLo
		mid := sMid / 2
		nbm := int(beats[pyi(mid, len(beats))].NumBar)
		if nbm == 1 {
			w20 = mid
		} else {
			w20 = mid - nbm + 1
		}
		sumS, sumA := 0.0, 0.0
		P20 := bpos(w20)
		for i := 0; i < winLo; i++ {
			loJ := max(i, 5) - 5
			hiJ := winLo - 1
			if i+5 < winLo {
				hiJ = i + 5
			}
			dd4 := float64(spb * float64(w20-i))
			d6 := dd4 - P20
			d5 := d6 + bpos(loJ)
			d16 := math.Abs(d5)
			if loJ <= hiJ {
				for j := loJ; j <= hiJ; j++ {
					d17 := d6 + bpos(j)
					d18 := math.Abs(d17)
					d7 := fp.Fminnm(d16, d18)
					if d16 > d18 {
						d5 = d17
					}
					d16 = d7
				}
			}
			d7 := d16
			selfdev := (dd4 + bpos(i)) - P20
			a6 := d7 * 1.25
			var av, sv float64
			if a6 > math.Abs(selfdev) {
				av, sv = math.Abs(selfdev), selfdev
			} else {
				av, sv = d7, d5
			}
			sumS = sv + sumS
			sumA = av + sumA
		}
		for i := winHi + 1; i < cntb; i++ {
			loJ := winHi + 1
			if i-5 > winHi {
				loJ = i - 5
			}
			hiJ := cntb - 1
			if i+5 < cntb {
				hiJ = i + 5
			}
			d3 := float64(spb * float64(w20-i))
			d6 := d3 - P20
			d5 := d6 + bpos(loJ)
			d7 := math.Abs(d5)
			for j := loJ; j <= min(hiJ, cntb-1); j++ {
				d17 := d6 + bpos(j)
				d18 := math.Abs(d17)
				d16 := fp.Fminnm(d7, d18)
				if d7 > d18 {
					d5 = d17
				}
				d7 = d16
			}
			d16 := d7
			selfdev := (d3 + bpos(i)) - P20
			a4 := d16 * 1.25
			var av, sv float64
			if a4 > math.Abs(selfdev) {
				av, sv = math.Abs(selfdev), selfdev
			} else {
				av, sv = d16, d5
			}
			sumS = sv + sumS
			sumA = av + sumA
		}
		w8 := winLo + cntb - winHi - 1
		mabs := 0.0
		if w8 != 0 {
			mabs = sumA / float64(w8)
		}
		if mabs > float64(spb*0.3) {
			if float64(w8)/float64(cntb) > 0.5 {
				if sumS <= 0.0 {
					d8 = spb * -0.5
				} else {
					d8 = spb * 0.5
				}
			}
		}
	}

	meandev := 0.0
	count := winHi - winLo + 1
	if winHi-winLo >= 0 {
		P20 := bpos(w20)
		devs := make([]float64, 0, count)
		for i := winLo; i <= winHi; i++ {
			ex := fp.FMA(spb, float64(i-w20), P20)
			devs = append(devs, bpos(i)-ex)
		}
		var nv int
		var tot float64
		if count-1 >= 8 {
			r := count & 7
			if r != 0 {
				nv = count - r
			} else {
				nv = count - 8
			}
			var acc [4][2]float64
			for b0 := 0; b0 < nv; b0 += 8 {
				for q := 0; q < 4; q++ {
					acc[q][0] = devs[b0+2*q] + acc[q][0]
					acc[q][1] = devs[b0+2*q+1] + acc[q][1]
				}
			}
			v0, v1 := acc[1][0]+acc[0][0], acc[1][1]+acc[0][1]
			v0, v1 = acc[2][0]+v0, acc[2][1]+v1
			v0, v1 = acc[3][0]+v0, acc[3][1]+v1
			tot = v0 + v1
		}
		for _, x := range devs[nv:] {
			tot = x + tot
		}
		meandev = tot / float64(count)
	}
	base := (meandev + d8) + bpos(w20)
	grid := make([]float64, cntb)
	for i := 0; i < cntb; i++ {
		g := fp.FMA(spb, float64(i-w20), base)
		grid[i] = g
		beats[i].Pos = fp.Fcvtzs32(g + 0.5)
		beats[i].NumBar = int32(cmod4(nbase+i) + 1)
	}
	for i := 0; i < cntb-1; i++ {
		beats[i].Interval = float32(float64((grid[i+1]-grid[i])*1000.0) / srd)
	}
	if cntb >= 2 {
		beats[cntb-1].Interval = beats[cntb-2].Interval
	}

	for i := range beats {
		beats[i].Pos = beats[i].Pos + offset
	}
	ivl := float32(60000.0) / bpm
	if cntb >= 1 {
		first := beats[0]
		nh := int(fp.Fcvtzs32(float64(first.Pos) / spb))
		lastI := min(cntb-1, len(beats)-1)
		posL := beats[lastI].Pos
		head := make([]BeatInfo, 0, max(nh, 0))
		for r := 1; r <= nh; r++ {
			q := fp.Fcvtzs32(fp.FMA(-spb, float64(r), 0.5) + float64(first.Pos))
			q = max(q, 0)
			mm := cmod4(int(first.NumBar) - 1 - r)
			nbv := mm + 1
			if mm < 0 {
				nbv = mm + 5
			}
			head = append(head, BeatInfo{I10: -256, Interval: ivl, NumBar: int32(nbv), Pos: q})
		}
		slices.Reverse(head)
		beats = append(head, beats...)
		nt := int(fp.Fcvtzs32(float64(int64(total)-int64(posL)) / spb))
		if nt >= 1 {
			lastb := beats[len(beats)-1]
			for r := 1; r <= nt; r++ {
				q := fp.Fcvtzs32(fp.FMA(spb, float64(r), 0.5) + float64(lastb.Pos))
				if total < q {
					q = total
				}
				nbv := cmod4(int(lastb.NumBar)+r-1) + 1
				beats = append(beats, BeatInfo{I10: -256, Interval: ivl, NumBar: int32(nbv), Pos: q})
			}
		}
	}
	if o.StopAfterGrid {
		return Result{Beats: beats, Bpm: bpm, Flag: outFlag, Valid: true}
	}

	if !o.Varied {
		if u == nil {
			raise(ErrNeedUBA)
		}
		bpm = Adjust(u, bpm, &beats)
	}
	bpm = Tail(beats, bpm, sr, u)
	return Result{Beats: beats, Bpm: bpm, Flag: outFlag, Valid: true}
}
