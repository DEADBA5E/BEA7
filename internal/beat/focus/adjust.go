package focus

import (
	"math"
	"runtime"
	"sync"
	"weak"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

func kd(h uint64) float64 { return math.Float64frombits(h) }
func kf(h uint32) float64 { return float64(math.Float32frombits(h)) }

var (
	dblEps  = kd(0x3CB0000000000000)
	f0004   = math.Float32frombits(0x3B83126F)
	f005    = kf(0x3D4CCCCD)
	k00015  = kd(0x3F589374BC6A7EFA)
	k005    = kd(0x3FA999999999999A)
	k0075   = kd(0x3FB3333333333333)
	k01     = kd(0x3FB999999999999A)
	k035    = kd(0x3FD6666666666666)
	k04     = kd(0x3FD999999999999A)
	k065    = kd(0x3FE4CCCCCCCCCCCD)
	k07     = kd(0x3FE6666666666666)
	k096    = kd(0x3FEEB851EB851EB8)
	k09995  = kd(0x3FEFFBE76C8B4396)
	k1000   = kd(0x408F400000000000)
	k10005  = kd(0x3FF0020C49BA5E35)
	k179982 = kd(0x40667F6C8B439581)
	k180    = kd(0x4066800000000000)
	k1_32   = kd(0x3FA0000000000000)
	k1_60   = kd(0x3F91111111111111)
	k60     = kd(0x404E000000000000)
	k60000  = kd(0x40ED4C0000000000)
	k70     = kd(0x4051800000000000)
	k70007  = kd(0x40518072B020C49C)
	kM005   = kd(0xBFA999999999999A)
	kStep   = kd(0x3F10624DD2F1A9FC)
	neg0    = kd(0x8000000000000000)
)

const (
	// ! Guard against the binary's unbounded bpmAdjust scan (it would hang).
	maxScan     = 100000
	w1BpmAdjust = 0x33
)

type tparams struct {
	bpm                 float64
	f08, f20, s4, start int32
}

type tentry struct {
	p        *tparams
	verbatim []int32
}

func (e tentry) table() []int32 {
	if e.p == nil {
		return e.verbatim
	}
	return beatTable(*e.p)
}

var (
	tablesMu sync.Mutex
	tablesOf = map[weak.Pointer[uba.UnitBeatAdjust]]*[]tentry{}
)

func tablesFor(u *uba.UnitBeatAdjust) *[]tentry {
	wp := weak.Make(u)
	tablesMu.Lock()
	defer tablesMu.Unlock()
	if t, ok := tablesOf[wp]; ok {
		return t
	}
	t := &[]tentry{}
	for _, v := range u.F58 {
		*t = append(*t, tentry{verbatim: v})
	}
	tablesOf[wp] = t
	runtime.AddCleanup(u, func(k weak.Pointer[uba.UnitBeatAdjust]) {
		tablesMu.Lock()
		delete(tablesOf, k)
		tablesMu.Unlock()
	}, wp)
	return t
}

type adj struct {
	W, h int32
	f1c  int32
	// ! f_28 is a double in the binary; UnitBeatAdjust.F28 receives its integral value.
	f28  float64
	tabs *[]tentry
	u    *uba.UnitBeatAdjust
}

func half(u *uba.UnitBeatAdjust) int32 { return fp.Fcvtzs32(float64(u.F0c) * k005) }

func newAdj(u *uba.UnitBeatAdjust) *adj {
	h := half(u)
	return &adj{W: int32(2 * h), f1c: u.F1c, f28: float64(u.F28), h: h, tabs: tablesFor(u), u: u}
}

func (a *adj) scratch(p *[]float64) []float64 {
	W := int(a.W)
	if len(*p) < max(W, 1) {
		*p = make([]float64, max(W, 1))
	}
	return *p
}

func beatTable(p tparams) []int32 {
	period := float64(float64(p.s4)*k60) / p.bpm
	lim := math.Floor(float64(p.f08) * 0.25)
	out := make([]int32, 0, int(p.f20)+8)
	var d12 float64
	for k := int32(0); k < p.f20; k++ {
		d12 = fp.FMA(period, float64(k), float64(p.start))
		if d12 < lim {
			out = append(out, int32(math.Trunc(d12+0.5)))
		}
	}
	for d9 := d12 + period; d9 < lim; d9 = d9 + period {
		out = append(out, int32(math.Trunc(d9+0.5)))
	}
	return out
}

// ! UnitBeatAdjust::createBeatData @10113f9b4
func (a *adj) createBeatData(bpm float64, start int32) ([]int32, bool) {
	u := a.u
	if !(bpm > 0.0) || start < 0 || u.F1c <= start || u.F20 < 1 {
		return nil, false
	}
	p := &tparams{bpm: bpm, f08: u.F08, f20: u.F20, s4: u.F0c, start: start}
	*a.tabs = append(*a.tabs, tentry{p: p})
	return beatTable(*p), true
}

func (a *adj) windowSum(g []int32, acc []int64) {
	clear(acc)
	h, W, f1c := a.h, a.W, a.f1c
	f70 := a.u.F70
	if W < 1 || W > f1c || int(W) > len(f70) {
		return
	}
	// ! |sum| <= 32768*65000 < 2^31 for up to 65000 rows, so int32 accumulation is exact.
	acc32 := make([]int32, W)
	rows := 0
	flush := func() {
		for i, v := range acc32 {
			acc[i] += int64(v)
		}
		clear(acc32)
		rows = 0
	}
	for _, c := range g {
		s := c - h
		if s < 0 || c+h > f1c {
			continue
		}
		row := f70[s : s+W]
		row = row[:len(acc32)]
		for i, v := range row {
			acc32[i] += int32(v)
		}
		rows++
		if rows >= 65000 {
			flush()
		}
	}
	flush()
}

// ! UnitBeatAdjust::manageWave @10113fe3c
func (a *adj) waveMax(g []int32, n int32, acc []int64) float64 {
	m := min(len(g), int(max(n, 0)))
	if m >= 3 {
		a.windowSum(g[1:m-1], acc)
	} else {
		clear(acc)
	}
	if a.W < 1 {
		return 0
	}
	mx := acc[0]
	for _, v := range acc[1:] {
		mx = max(mx, v)
	}
	return fp.Fmaxnm(0.0, float64(mx))
}

func npMax(x []float64) float64 {
	m := x[0]
	for _, v := range x {
		if v != v {
			return v
		}
		if v > m {
			m = v
		}
	}
	return m
}

func npMin(x []float64) float64 {
	m := x[0]
	for _, v := range x {
		if v != v {
			return v
		}
		if v < m {
			m = v
		}
	}
	return m
}

func npArgmax(x []float64) int {
	k := 0
	for i, v := range x {
		if v != v {
			return i
		}
		if v > x[k] {
			k = i
		}
	}
	return k
}

func npArgmin(x []float64) int {
	k := 0
	for i, v := range x {
		if v != v {
			return i
		}
		if v < x[k] {
			k = i
		}
	}
	return k
}

func argmaxFirst(x []float64) (int, float64) {
	if len(x) == 0 {
		return 0, 0
	}
	mx := npMax(x)
	if 0 < mx {
		return npArgmax(x), mx
	}
	return 0, 0
}

// ! findpeaks_x @10116cb88
func findpeaks(N int, x []float64) (q []int, pks, prom []float64) {
	if N < 2 {
		return nil, nil, nil
	}
	y := x[:N]
	rising := make([]bool, N-1)
	for i := range rising {
		rising[i] = !(y[i]-y[i+1] >= 0.0)
	}
	for i := 0; i+1 < N-1; i++ {
		if rising[i] && !rising[i+1] {
			q = append(q, i+1)
		}
	}
	if len(q) < 1 {
		return nil, nil, nil
	}
	left := make([]int, N)
	right := make([]int, N)
	st := make([]int, 0, 64)
	for i := 0; i < N; i++ {
		v := y[i]
		for len(st) > 0 && y[st[len(st)-1]] <= v {
			st = st[:len(st)-1]
		}
		left[i] = -1
		if len(st) > 0 {
			left[i] = st[len(st)-1]
		}
		st = append(st, i)
	}
	st = st[:0]
	for i := N - 1; i >= 0; i-- {
		v := y[i]
		for len(st) > 0 && y[st[len(st)-1]] <= v {
			st = st[:len(st)-1]
		}
		right[i] = -1
		if len(st) > 0 {
			right[i] = st[len(st)-1]
		}
		st = append(st, i)
	}
	pks = make([]float64, len(q))
	prom = make([]float64, len(q))
	for t, qq := range q {
		lb := max(left[qq], 0)
		lmin := npMin(y[lb : qq+2])
		rb := N - 1
		if right[qq] >= 0 {
			rb = min(right[qq]+1, N-1)
		}
		rmin := npMin(y[qq : rb+1])
		pks[t] = y[qq]
		prom[t] = y[qq] - fp.Fmaxnm(lmin, rmin)
	}
	return q, pks, prom
}

type peakState struct {
	bpm, score float64
	flag       bool
	idx        int32
}

type cand struct {
	b       float64
	compute bool
	entry   tentry
	table   []int32
}

// ! UnitBeatAdjust::getPeakBpm @10113f004
func (a *adj) getPeakBpm(bpm0 float64, w1 int, start, nlen int32, st *peakState) {
	u := a.u
	if start < 0 || !(bpm0 > 0.0) {
		return
	}
	if !(1 <= w1 && w1 <= 51) || nlen < 1 || u.F1c <= start {
		return
	}
	N := w1 * 32
	cs := make([]cand, N)
	for k := range cs {
		b := fp.FMA(float64(k), kStep, bpm0)
		b = fp.Fmaxnm(b, k70)
		if k180 < b {
			b = k180
		}
		g, ok := a.createBeatData(b, start)
		c := cand{b: b}
		idx := u.F18
		if idx >= 0 && int(idx) < len(*a.tabs) && a.h >= 1 {
			c.compute = true
			if ok {
				c.table = g
			} else {
				c.entry = (*a.tabs)[idx]
			}
		}
		cs[k] = c
		u.F18 = u.F18 + 1
	}
	vals := make([]float64, N)
	var wg sync.WaitGroup
	next := make(chan int, N)
	for k := range cs {
		if cs[k].compute {
			next <- k
		}
	}
	close(next)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			acc := make([]int64, max(a.W, 0))
			for k := range next {
				g := cs[k].table
				if g == nil {
					g = cs[k].entry.table()
				}
				vals[k] = a.waveMax(g, nlen, acc)
			}
		})
	}
	wg.Wait()
	bpms := make([]float64, N)
	scores := make([]float64, N)
	tmp := 0.0
	idx0 := u.F18 - int32(N)
	for k := range cs {
		if cs[k].compute {
			tmp = vals[k]
		}
		bpms[k] = cs[k].b
		scores[k] = tmp
		if !(st.score >= tmp) {
			st.score = tmp
			st.bpm = cs[k].b
			st.idx = idx0 + int32(k)
		}
	}
	pq, pks, prom := findpeaks(N, scores)
	npk := len(pks)
	st.flag = true
	if npk >= 21 {
		thr := st.score * k0075
		anyp := false
		for _, v := range prom[10 : npk-10] {
			if v > thr {
				anyp = true
				break
			}
		}
		if anyp {
			st.flag = false
			d0 := 0.0
			w11 := 0
			for j := 0; j < npk; j++ {
				if d0 < prom[j] {
					w11 = pq[j]
					d0 = prom[j]
				}
			}
			st.bpm = bpms[w11]
			thr2 := st.score * 0.75
			c := 0
			for _, v := range pks {
				if v > thr2 {
					c++
				}
			}
			if float64(c)/float64(npk) > 0.5 {
				st.flag = true
			}
		}
	}
	r := fp.Frinta(bpm0 + k005)
	if r >= bpm0 && !(r > bpm0+k01) {
		st.flag = false
	}
	if !(st.bpm > k70007 && st.bpm < k179982) {
		st.flag = false
	}
}

func crem(a, b int32) int32 {
	if b == 0 {
		return a
	}
	return a % b
}

func absI32(v int32) int64 { return absI64(int64(v)) }

// ! UnitBeatAdjust::reflectBeatData @10113f64c
func (a *adj) reflectBeatData(newBpm float64, bpmRef *float32, beats *[]BeatInfo, idx int32) {
	u := a.u
	if !(newBpm > 0.0) || idx < 0 {
		return
	}
	if int32(len(*a.tabs)) <= idx {
		return
	}
	if !(float64(*bpmRef) > 0.0) || len(*beats) == 0 {
		return
	}
	if fp.Fcvtzs32(newBpm*k1000) == fp.Fcvtzs32(float64(*bpmRef)*k1000) {
		return
	}
	g := (*a.tabs)[idx].table()
	M := int32(len(g))
	w8 := u.F20
	for w8 != M {
		if w8 > M {
			*beats = (*beats)[:len(*beats)-1]
			w8--
			u.F20 = w8
			continue
		}
		bs := *beats
		nb := bs[pyi(int(w8)-1, len(bs))]
		bs = append(bs, nb)
		e := &bs[pyi(int(u.F20), len(bs))]
		if e.NumBar == 4 {
			e.NumBar = 1
		} else {
			e.NumBar++
		}
		e.B14 = 0
		*beats = bs
		u.F20 = u.F20 + 1
		w8 = u.F20
	}
	bs := *beats
	var p0 int32
	if M >= 1 {
		p0 = 4 * g[0]
	}
	mx := bs[0].NumBar
	w10 := mx - 1
	if M > 1 {
		best := absI32(bs[0].Pos - p0)
		for j := int32(1); j < M; j++ {
			nbj := bs[j].NumBar
			if !(mx > nbj) {
				mx = nbj
			}
			dj := absI32(bs[j].Pos - p0)
			if best > dj {
				w10 = nbj - 1
			}
			best = min(best, dj)
		}
	}
	if M >= 1 {
		ivl := float32(k60000 / newBpm)
		for j := int32(0); j < M; j++ {
			bs[j].Pos = 4 * g[j]
			bs[j].Interval = ivl
			bs[j].NumBar = crem(w10+j, mx) + 1
		}
	}
	*bpmRef = float32(newBpm)
}

func firstStart(beats []BeatInfo, shift int32) int32 {
	n := len(beats)
	if n < 1 {
		return -1
	}
	k := 0
	p := beats[0].Pos + shift
	for p <= -4 && k+1 < n {
		k++
		p = beats[k].Pos + shift
	}
	return p / 4
}

type scanRes struct {
	best, sel float64
	bidx      int32
	last      float64
}

func (a *adj) scan(b, step float64, start, nlen int32, st *peakState) scanRes {
	var r scanRes
	for calls := 1; ; calls++ {
		st.score = 0
		a.getPeakBpm(b, w1BpmAdjust, start, nlen, st)
		b = b + step
		if r.best < st.score {
			r.sel = st.bpm
			r.bidx = st.idx
		}
		r.best = fp.Fmaxnm(r.best, st.score)
		if !st.flag {
			break
		}
		if calls > maxScan {
			raise(ErrScanHang)
		}
	}
	r.last = st.bpm
	return r
}

func (a *adj) refine(last float64, start, nlen int32, st *peakState, r scanRes) scanRes {
	rr := fp.Frinta(last)
	if last != rr && last >= float64(rr*k09995) && last <= float64(rr*k10005) {
		st.score = 0
		a.getPeakBpm(rr+kM005, w1BpmAdjust, start, nlen, st)
		if !(r.best >= st.score) {
			r.sel, r.bidx, r.best = st.bpm, st.idx, st.score
		}
	}
	return r
}

func (a *adj) stage(fracHalf, fracGt bool, start, nlen int32, firstB, halfDownB0 float64) scanRes {
	st := &peakState{flag: true}
	var r scanRes
	if fracHalf {
		r1 := a.scan(firstB, k005, start, nlen, st)
		st2 := &peakState{flag: true}
		b2 := halfDownB0
		var r2 scanRes
		for calls := 1; ; calls++ {
			b2 = b2 + kM005
			st2.score = 0
			a.getPeakBpm(b2, w1BpmAdjust, start, nlen, st2)
			if r2.best < st2.score {
				r2.bidx = st2.idx
				r2.sel = st2.bpm
			}
			r2.best = fp.Fmaxnm(r2.best, st2.score)
			if !st2.flag {
				break
			}
			if calls > maxScan {
				raise(ErrScanHang)
			}
		}
		if r1.best < r2.best {
			r.sel, r.bidx = r2.sel, r2.bidx
		} else {
			r.sel, r.bidx = r1.sel, r1.bidx
		}
		r.best = fp.Fmaxnm(r1.best, r2.best)
		r.last = r1.last
	} else {
		step := kM005
		if fracGt {
			step = k005
		}
		r = a.scan(firstB, step, start, nlen, st)
	}
	return a.refine(r.last, start, nlen, st, r)
}

// ! UnitBeatAdjust::bpmAdjust @10113dfd4
func (a *adj) bpmAdjust(bpmRef *float32, beats *[]BeatInfo, nlen int32) {
	if nlen < 1 {
		return
	}
	s8 := *bpmRef
	if !(float64(s8) > f005) {
		return
	}
	if len(*beats) == 0 {
		return
	}
	start1 := firstStart(*beats, 0)
	fr1 := s8 - float32(math.Floor(float64(s8)))
	r1 := a.stage(fr1 == 0.5, fr1 > 0.5, start1, nlen, float64(s8)+kM005, float64(*bpmRef))
	d8 := r1.sel
	shift := int32(0)
	if math.Abs(d8) > dblEps {
		shift = fp.Fcvtzs32(float64(float64(a.u.F0c)*30.0)/d8 + 0.5)
	}
	start2 := firstStart(*beats, shift)
	fr2 := d8 - math.Floor(d8)
	r2 := a.stage(fr2 == 0.5, fr2 > 0.5, start2, nlen, d8+kM005, d8)
	if r1.best >= float64(r2.best*k096) {
		a.reflectBeatData(d8, bpmRef, beats, r1.bidx)
	} else {
		bs := *beats
		for i := range bs {
			bs[i].Pos = bs[i].Pos + shift
		}
		a.reflectBeatData(r2.sel, bpmRef, beats, r2.bidx)
	}
}

func seq32(buf []float64, M int) []float64 {
	s := make([]float64, M)
	copy(s, buf[:M])
	for t := 1; t < 32; t++ {
		for i := range s {
			s[i] = s[i] + buf[t+i]
		}
	}
	return s
}

func tree32(buf []float64, M int) []float64 {
	out := make([]float64, M)
	for i := range out {
		e := buf[i : i+32]
		C := (e[0] + e[1]) + (e[2] + e[3])
		E := (e[4] + e[5]) + e[6]
		K := ((e[7] + e[8]) + e[9]) + e[10]
		Q := (((e[11] + e[12]) + e[13]) + e[14]) + e[15]
		W := ((((e[16] + e[17]) + e[18]) + e[19]) + e[20]) + e[21]
		Z := (((((e[22] + e[23]) + e[24]) + e[25]) + e[26]) + e[27]) + e[28]
		AA := (e[29] + e[30]) + e[31]
		out[i] = (((((C + E) + K) + Q) + W) + Z) + AA
	}
	return out
}

type findOut struct {
	d    float64
	flag bool
	i    int32
}

func diffs(sm []float64) []float64 {
	if len(sm) < 2 {
		return nil
	}
	d := make([]float64, len(sm)-1)
	for j := range d {
		d[j] = sm[j+1] - sm[j]
	}
	return d
}

// ! UnitBeatAdjust::SubAll @101140bd8
func (a *adj) subAll(W int, out *findOut) {
	if W < 0x22 || W > int(2*a.h) {
		return
	}
	M := W - 32
	f30 := a.u.F30
	sm := seq32(f30, M)
	for i := range sm {
		sm[i] *= k1_32
	}
	w28, d9 := argmaxFirst(sm)
	d := diffs(sm)
	d8 := 0.0
	if len(d) > 0 {
		d8 = 0.25 * fp.Fmaxnm(0.0, npMax(d))
	}
	pq, pks, prom := findpeaks(M, sm)
	d0 := d9 * k04
	w8, w9 := 0, 0
	if npk := len(pks); npk != 0 {
		mp := fp.Fmaxnm(0.0, npMax(pks))
		mpr := fp.Fmaxnm(0.0, npMax(prom))
		d3 := mp * k065
		d2 := mpr * 0.25
		for k := 0; k < npk; k++ {
			if pks[k] > d3 && prom[k] > d2 {
				w8 = pq[k] + 1
				if k > 0 {
					d1q := mp * 0.25
					for j := k - 1; j >= 0; j-- {
						if pks[j] > d1q && prom[j] > d2 {
							w9 = pq[j] + 1
						}
					}
				}
				break
			}
		}
	}
	x11 := 0
	if w28 >= 2 {
		x11 = npArgmin(sm[:w28])
	}
	out.d, out.i = 0, 0
	if w9 < w8 {
		c := 0
		for j := w9; j < w8; j++ {
			if d[j] > d8 && sm[j] > d0 && j > x11 {
				if c >= 7 {
					out.i = int32(j + 8)
					out.d = f30[j+8]
					break
				}
				c++
			} else {
				c = 0
			}
		}
	}
	var amax int
	var mx float64
	anyb := false
	if W > 0 {
		amax, mx = argmaxFirst(f30[:W])
		for _, v := range f30[:W] {
			if v < float64(mx*k07) {
				anyb = true
				break
			}
		}
	}
	a.f28 = mx
	a.u.F28 = int64(mx)
	if (out.i == 0 && out.d == 0.0) || !anyb {
		out.d = mx
		out.i = int32(amax)
	}
}

func laneSum8(x []float64, init0 float64) float64 {
	n := len(x)
	if n < 8 {
		s := init0
		for _, v := range x {
			s = v + s
		}
		return s
	}
	n8 := n &^ 7
	var acc [8]float64
	acc[0] = init0
	for t := 0; t < n8; t += 8 {
		for l := range 8 {
			acc[l] = x[t+l] + acc[l]
		}
	}
	a0, a1 := acc[2]+acc[0], acc[3]+acc[1]
	a0, a1 = acc[4]+a0, acc[5]+a1
	a0, a1 = acc[6]+a0, acc[7]+a1
	s := a0 + a1
	for _, v := range x[n8:] {
		s = v + s
	}
	return s
}

func laneSumsq8(x []float64) float64 {
	n := len(x)
	if n < 8 {
		s := 0.0
		for _, v := range x {
			s = fp.FMA(v, v, s)
		}
		return s
	}
	n8 := n &^ 7
	var acc [8]float64
	for t := 0; t < n8; t += 8 {
		for l := range 8 {
			v := x[t+l]
			acc[l] = fp.FMA(v, v, acc[l])
		}
	}
	a0, a1 := acc[2]+acc[0], acc[3]+acc[1]
	a0, a1 = acc[4]+a0, acc[5]+a1
	a0, a1 = acc[6]+a0, acc[7]+a1
	s := a0 + a1
	for _, v := range x[n8:] {
		s = fp.FMA(v, v, s)
	}
	return s
}

// ! UnitBeatAdjust::SubEach @101141514
func (a *adj) subEach(buf []float64, W int, out *findOut) {
	if W < 0x22 || W > int(2*a.h) {
		return
	}
	M, M2 := W-32, W-33
	sm := tree32(buf, M)
	for i := range sm {
		sm[i] *= k1_32
	}
	w23, d10 := argmaxFirst(sm)
	d := diffs(sm)
	d11 := 0.0
	if len(d) > 0 {
		d11 = fp.Fmaxnm(0.0, npMax(d))
	}
	mean := laneSum8(d, 0) / float64(M2)
	dm := make([]float64, len(d))
	for i, v := range d {
		dm[i] = v - mean
	}
	vr := laneSumsq8(dm)
	mx28 := a.f28
	d8, d9 := 0.0, 0.0
	if math.Abs(mx28) > dblEps {
		d8 = d11 / mx28
		d9 = vr / float64(mx28*float64(M2))
	}
	pq, pks, prom := findpeaks(M, sm)
	w8 := 0
	if npk := len(pks); npk != 0 {
		mp := fp.Fmaxnm(0.0, npMax(pks)) * 0.75
		mpr := fp.Fmaxnm(0.0, npMax(prom)) * 0.25
		for k := 0; k < npk; k++ {
			if pks[k] > mp && prom[k] > mpr {
				w8 = pq[k] + 1
				break
			}
		}
	}
	var w9 int
	var minv float64
	if w23 <= 1 {
		w9, minv = 0, sm[0]
	} else {
		w9 = npArgmin(sm[:w23])
		minv = sm[w9]
	}
	d2 := d10 * k04
	thr := d2
	if d2 < minv {
		thr = fp.FMA(d10-minv, k04, minv)
	}
	out.d, out.i = 0, 0
	var w8n, w9n int
	var d0 float64
	if w9+1 < w8 {
		thd := d11 * 0.25
		c := 0
		for j := w9 + 1; j < w8; j++ {
			if d[j] > thd && sm[j] > thr {
				if c >= 4 {
					w8n = j + 11
					d0 = buf[w8n]
					out.d, out.i = d0, int32(w8n)
					break
				}
				c++
			} else {
				c = 0
			}
		}
		c = 0
		for j := w9 + 1; j < w8; j++ {
			if sm[j] > thr {
				if c >= 9 {
					w9n = j + 6
					break
				}
				c++
			} else {
				c = 0
			}
		}
	}
	b := buf[:W]
	amx, mxb, mnb := npArgmax(b), npMax(b), npMin(b)
	rmin, rrng := 0.0, 0.0
	if math.Abs(mxb) > dblEps {
		rmin = mnb / mxb
		rrng = (mxb - mnb) / mxb
	}
	tail := b[amx:W]
	mina := npMin(tail)
	d6 := mxb - mina
	q := d6 * 0.25
	cntp := 0
	vv := make([]float64, len(tail))
	for i, x := range tail {
		v := x - mina
		if v > q {
			cntp++
			vv[i] = v
		} else {
			vv[i] = neg0
		}
	}
	ssum := laneSum8(vv[1:], vv[0])
	d5 := 1.0
	if math.Abs(d6) > dblEps {
		d5 = d6
	}
	w10 := false
	for _, v := range b {
		if v < float64(mxb*k07) {
			w10 = true
			break
		}
	}
	flag := false
	switch {
	case (w8n == 0 && d0 == 0.0) || !w10 || int32(w9n) < int32(w8n-20):
		flag = true
	case cntp <= 19 && ssum/d5 < 10.0:
		flag = true
	case d8 < k00015 && d9 < k01:
		flag = true
	case rmin > k035 && !(rrng >= k065):
		flag = true
	}
	if flag {
		out.flag = true
	}
}

// ! UnitBeatAdjust::findBeatPositionForBeat @101140168
func (a *adj) findBeatPositionForBeat(W int, out *findOut) {
	if W < 1 || W > int(2*a.h) {
		return
	}
	a.subAll(W, out)
	u := a.u
	var res [4]findOut
	for k, buf := range [][]float64{u.F38, u.F40, u.F48, u.F50} {
		a.subEach(buf, W, &res[k])
	}
	w8 := int32(0)
	if !res[0].flag && res[0].i > 0 {
		w8 = res[0].i
	}
	for _, e := range res[1:] {
		if !e.flag && w8 < e.i {
			w8 = e.i
		}
	}
	if !(out.i > w8-35) {
		out.i = w8
	}
}

// ! UnitBeatAdjust::offsetBeatPosition @1011402e0
func (a *adj) offsetBeatPosition(h, idx int32, beats *[]BeatInfo) {
	u := a.u
	if h < 0 {
		return
	}
	W := 2 * half(u)
	bs := *beats
	if W < idx || idx < 0 || W < h || len(bs) == 0 {
		return
	}
	n := len(bs)
	P := fp.Fcvtzs32(float64(float32(u.F0c) * (f0004 * bs[0].Interval)))
	total := u.F08
	delta := (idx - h) << 2
	neg, over := 0, 0
	for i := range bs {
		p := bs[i].Pos + delta
		bs[i].Pos = p
		if p < 0 {
			neg++
		}
		if p+delta > total {
			over++
		}
	}
	if neg > 0 {
		bs = bs[neg:]
		n -= neg
	}
	if over > 0 {

		st := len(bs) - over
		if st < 0 {
			st = max(st+len(bs), 0)
		}
		bs = bs[:st]
		n -= over
	}
	if len(bs) > 0 && bs[0].Pos >= P && P <= 0 {
		raise(ErrScanHang)
	}
	var head []BeatInfo
	for len(bs) > 0 || len(head) > 0 {
		first := bs
		var f BeatInfo
		if len(head) > 0 {
			f = head[len(head)-1]
		} else {
			f = first[0]
		}
		if !(f.Pos >= P) {
			break
		}
		nb := f
		nb.Pos = f.Pos - P
		if f.NumBar-1 == 0 {
			nb.NumBar = 4
		} else {
			nb.NumBar = f.NumBar - 1
		}
		nb.B14 = 0
		head = append(head, nb)
		n++
	}
	if len(head) > 0 {
		for i, j := 0, len(head)-1; i < j; i, j = i+1, j-1 {
			head[i], head[j] = head[j], head[i]
		}
		bs = append(head, bs...)
	}
	if len(bs) > 0 && bs[pyi(n-1, len(bs))].Pos+P <= total {
		for {
			nb := bs[pyi(n-1, len(bs))]
			p := nb.Pos + P
			nb.Pos = p
			if nb.NumBar == 4 {
				nb.NumBar = 1
			} else {
				nb.NumBar++
			}
			nb.B14 = 0
			bs = append(bs, nb)
			n++
			if p+P > total {
				break
			}
		}
	}
	*beats = bs
	u.F20 = int32(n)
}

// ! UnitBeatAdjust::beatPositionAdjust @10113e7b0
func (a *adj) beatPositionAdjust(beats *[]BeatInfo) {
	bs := *beats
	n := len(bs)
	if n == 0 {
		return
	}
	u := a.u
	var out findOut
	h, W := a.h, int(a.W)
	bufs := []*[]float64{&u.F30, &u.F38, &u.F40, &u.F48, &u.F50}
	if h >= 1 {
		for _, p := range bufs {
			b := a.scratch(p)
			clear(b[:max(W, 1)])
		}
	}
	if n >= 3 {
		cen := make([]int32, n-2)
		cls := [4][]int32{}
		for i := 1; i < n-1; i++ {
			c := bs[i].Pos / 4
			cen[i-1] = c
			cls[i&3] = append(cls[i&3], c)
		}
		acc := make([]int64, max(W, 0))
		put := func(dst []float64, g []int32) {
			a.windowSum(g, acc)
			for i := 0; i < W; i++ {
				dst[i] = float64(acc[i])
			}
		}
		put(u.F30, cen)
		put(u.F50, cls[0])
		put(u.F38, cls[1])
		put(u.F40, cls[2])
		put(u.F48, cls[3])
	}
	a.findBeatPositionForBeat(W, &out)
	a.offsetBeatPosition(h, out.i, beats)
}

// ! UnitBeatAdjust::analyze @10113df14
func Adjust(u *uba.UnitBeatAdjust, bpm float32, beats *[]BeatInfo) float32 {
	bpmRef := bpm
	if !(float64(bpmRef) > 0.0) || len(*beats) == 0 {
		return bpmRef
	}
	a := newAdj(u)
	n := len(*beats)
	u.F20 = int32(n)

	w3 := u.F20
	lim := int32(int64(u.F0c) * 900)
	if !(u.F1c < lim) {
		d1 := fp.FMA(float64((*beats)[0].Pos), -0.25, float64(lim))
		d0 := float64(bpmRef) * k1_60
		d0 = d0 * d1
		d0 = d0 / float64(u.F0c)
		w3 = fp.Fcvtzs32(d0)
	}
	a.bpmAdjust(&bpmRef, beats, w3)
	a.beatPositionAdjust(beats)
	return bpmRef
}
