package waveform

import (
	"cmp"
	"encoding/binary"
	"math"
	"sync"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

const (
	dblMin   = 0x1p-1022
	fltMin   = 0x1p-126
	mixScale = 0x3f00002000400080
	mixTie   = 0x3f50624dd2f1a9fc
	tinyBits = 0x0df0000000000000 << 1
	wholeLen = 1200
)

func color(in Input, r *Result) error {
	return colorAt(in, cmp.Or(in.ReaderSR, in.SR), r)
}

func colorAt(in Input, readerSR int, r *Result) error {
	c := newCreator(len(in.L)+1, readerSR)
	R := in.R
	if R == nil {
		R = in.L
	}
	c.feed(in.L, R, 2*in.SR)
	r.ColorPreview = previewBytes(c.whole())
	r.ColorDetail = detailBytes(c.colorZoom())
	r.BandPreview, r.Normalize = c.bandsWhole()
	r.BandDetail = c.bandsZoom(r.Normalize)
	return nil
}

type biquad struct {
	a1, a2     float64
	age        int
	b0, b1, b2 float64
	x1, x2     float64
	y1, y2     float64
}

type filterSpec struct {
	highPass bool
	omega    float64
}

var filterSpecs = [18]filterSpec{
	{highPass: false, omega: f64(0x40a3a28c59d5433b)},
	{highPass: false, omega: f64(0x4093a28c59d5433b)},
	{highPass: false, omega: f64(0x4093a28c59d5433b)},
	{highPass: true, omega: f64(0x4093a28c59d5433b)},
	{highPass: true, omega: f64(0x4093a28c59d5433b)},
	{highPass: false, omega: f64(0x40c88b2f704a9409)},
	{highPass: false, omega: f64(0x40c88b2f704a9409)},
	{highPass: true, omega: f64(0x40c88b2f704a9409)},
	{highPass: true, omega: f64(0x40c88b2f704a9409)},
	{highPass: false, omega: f64(0x4083a28c59d5433b)},
	{highPass: true, omega: f64(0x409d73d286bfe4d8)},
	{highPass: false, omega: f64(0x40d268639437ef07)},
	{highPass: true, omega: f64(0x40c268639437ef07)},
	{highPass: false, omega: f64(0x409d73d286bfe4d8)},
	{highPass: true, omega: f64(0x40988b2f704a9409)},
	{highPass: false, omega: f64(0x40bd73d286bfe4d8)},
	{highPass: true, omega: f64(0x40d268639437ef07)},
	{highPass: false, omega: f64(0x40eb9c955e53e68b)},
}

func design(s filterSpec, sr int) biquad {
	sin, cos := fp.Sincos(float64(float64(1/float64(sr)) * s.omega))
	alpha := float64(sin * f64(0x3fe6a09e667f3bcc))
	inv := 1 / (alpha + 1)
	f := biquad{a1: float64(float64(cos*-2) * inv), a2: fp.Fmsub(alpha, inv, inv), age: 3}
	if s.highPass {
		f.b0 = float64(fp.FMA(cos, 0.5, 0.5) * inv)
		f.b1 = float64(-(cos + 1) * inv)
	} else {
		f.b0 = float64(fp.Fmsub(cos, 0.5, 0.5) * inv)
		f.b1 = fp.Fmsub(cos, inv, inv)
	}
	f.b2 = f.b0
	return f
}

func z64(d float64) float64 {
	if d < dblMin && d > -dblMin {
		return math.Copysign(0, d)
	}
	return d
}

func c32(d float64) float32 {
	if d < fltMin && d > -fltMin {
		return float32(math.Copysign(0, d))
	}
	return float32(d)
}

func f64(b uint64) float64 { return math.Float64frombits(b) }

func tiny(v float64) bool { return math.Float64bits(v)<<1-1 < tinyBits-1 }

// ! Direct form I with the app's FMADD order. Its analysis threads run with FPCR.FZ = 1, so state that decays
// ! towards zero is flushed: within two samples of an input or output below 2^-800 every operation is flushed,
// ! elsewhere no result can be subnormal.
func (f *biquad) step(x float64) float64 {
	f.age++
	if tiny(x) {
		f.age = 0
	}
	var y float64
	if f.age > 2 {
		y = fp.FMA(f.x2, f.b2, fp.FMA(f.x1, f.b1, float64(x*f.b0))) - fp.FMA(f.y2, f.a2, float64(f.y1*f.a1))
	} else {
		ff := z64(fp.FMA(f.x2, f.b2, z64(fp.FMA(f.x1, f.b1, z64(float64(x*f.b0))))))
		y = z64(ff - z64(fp.FMA(f.y2, f.a2, z64(float64(f.y1*f.a1)))))
	}
	if tiny(y) {
		f.age = 0
	}
	f.x2, f.x1, f.y2, f.y1 = f.x1, x, f.y1, y
	return y
}

type lane struct {
	a1, a2, b0, b1, b2 float64
	x1, x2, y1, y2     float64
}

func (f *biquad) lane() lane {
	return lane{a1: f.a1, a2: f.a2, b0: f.b0, b1: f.b1, b2: f.b2, x1: f.x1, x2: f.x2, y1: f.y1, y2: f.y2}
}

func (f *biquad) store(l *lane) { f.x1, f.x2, f.y1, f.y2 = l.x1, l.x2, l.y1, l.y2 }

// ! out = b(a(in)), the two recursions interleaved with a one-sample skew so that they overlap.
func chain(a, b *biquad, in, out []float64) {
	if len(in) == 0 {
		return
	}
	prev := a.step(in[0])
	la, lb := a.lane(), b.lane()
	ageA, ageB := a.age, b.age
	for i := 1; i < len(in); i++ {
		x := in[i]
		if ageA < 2 || ageB < 2 || tiny(x) || tiny(prev) {
			a.store(&la)
			b.store(&lb)
			a.age, b.age = ageA, ageB
			out[i-1] = b.step(prev)
			prev = a.step(x)
			la, lb = a.lane(), b.lane()
			ageA, ageB = a.age, b.age
			continue
		}
		ya := fp.FMA(la.x2, la.b2, fp.FMA(la.x1, la.b1, float64(x*la.b0))) - fp.FMA(la.y2, la.a2, float64(la.y1*la.a1))
		yb := fp.FMA(lb.x2, lb.b2, fp.FMA(lb.x1, lb.b1, float64(prev*lb.b0))) - fp.FMA(lb.y2, lb.a2, float64(lb.y1*lb.a1))
		la.x2, la.x1, la.y2, la.y1 = la.x1, x, la.y1, ya
		lb.x2, lb.x1, lb.y2, lb.y1 = lb.x1, prev, lb.y1, yb
		ageA++
		ageB++
		if tiny(ya) {
			ageA = 0
		}
		if tiny(yb) {
			ageB = 0
		}
		out[i-1], prev = yb, ya
	}
	a.store(&la)
	b.store(&lb)
	a.age, b.age = min(ageA, 3), min(ageB, 3)
	out[len(in)-1] = b.step(prev)
}

func (f *biquad) run(in, out []float64) {
	l := f.lane()
	age := f.age
	for i, x := range in {
		if age < 2 || tiny(x) {
			f.store(&l)
			f.age = age
			out[i] = f.step(x)
			l, age = f.lane(), f.age
			continue
		}
		y := fp.FMA(l.x2, l.b2, fp.FMA(l.x1, l.b1, float64(x*l.b0))) - fp.FMA(l.y2, l.a2, float64(l.y1*l.a1))
		l.x2, l.x1, l.y2, l.y1 = l.x1, x, l.y1, y
		age++
		if tiny(y) {
			age = 0
		}
		out[i] = y
	}
	f.store(&l)
	f.age = min(age, 3)
}

type creator struct {
	a, b    int
	filters [18]biquad
	ms10    []int16
	ms12    []int16
	ms6     []int16
	ncz     int
	nms     int
}

func newCreator(length, readerSR int) *creator {
	sr := readerSR
	if sr == 0 {
		sr = 44100
	}
	c := &creator{
		ncz: int(fcvtpu32(float64(float64(length)*150.0) / float64(sr))),
		nms: int((int64(length)*1000 + int64(sr) - 1) / int64(sr)),
	}
	g, m := 1000, sr
	if m < 0 {
		m = -m
	}
	for m != 0 {
		g, m = m, g%m
	}
	c.a, c.b = 1000/g, sr/g
	for i, s := range filterSpecs {
		c.filters[i] = design(s, sr)
	}
	c.ms12 = make([]int16, 6*c.nms)
	c.ms10 = make([]int16, 5*c.nms)
	c.ms6 = make([]int16, 3*c.nms)
	return c
}

func fcvtpu32(x float64) uint32 {
	switch {
	case x != x || x <= 0:
		return 0
	case x >= 1<<32:
		return math.MaxUint32
	}
	return uint32(math.Ceil(x))
}

type section struct {
	bufs    [6][]float64
	c       *creator
	filters []biquad
	out     []int16
	stride  int
}

func (c *creator) feed(L, R []float32, block int) {
	secs := []*section{
		{c: c, filters: append([]biquad(nil), c.filters[0:9]...), out: c.ms12, stride: 6},
		{c: c, filters: append([]biquad(nil), c.filters[9:13]...), out: c.ms10, stride: 5},
		{c: c, filters: append([]biquad(nil), c.filters[13:18]...), out: c.ms6, stride: 3},
	}
	var wg sync.WaitGroup
	for _, s := range secs {
		wg.Go(func() { s.run(L, R, block) })
	}
	wg.Wait()
}

func (s *section) run(L, R []float32, block int) {
	for i := range s.bufs {
		s.bufs[i] = make([]float64, block)
	}
	cur := 0
	a, b := s.c.a, s.c.b
	for pos := 0; pos < len(L); pos += block {
		n := min(block, len(L)-pos)
		if s.c.nms <= cur {
			return
		}
		mix(s.bufs[0][:n], L[pos:pos+n], R[pos:pos+n])
		s.filter(n)
		perBlock := n * a / b
		if n*a >= b {
			for j := range min(perBlock, s.c.nms-cur) {
				start := (a - 1 + j*b) / a
				s.entry(s.out[(cur+j)*s.stride:][:s.stride], start, (j*b+a+b-1-start*a)/a)
			}
		}
		cur += perBlock
	}
}

func mix(dst []float64, L, R []float32) {
	k := f64(mixScale)
	for i := range dst {
		l, r := float64(float64(L[i])*k), float64(float64(R[i])*k)
		al, ar := math.Abs(l), math.Abs(r)
		switch {
		case !(math.Abs(al-ar) < f64(mixTie)):
			dst[i] = float64(l+r) * 0.5
		case al > ar:
			dst[i] = l
		default:
			dst[i] = r
		}
	}
}

// ! readWaveData's BandPassFilter::Operate calls; independent chains run concurrently (buf1 is the app's
// ! scratch buffer and ends up holding the last filter written to it, buf5 is extra scratch).
func (s *section) filter(n int) {
	b := func(i int) []float64 { return s.bufs[i][:n] }
	f := s.filters
	var wg sync.WaitGroup
	switch s.stride {
	case 6:
		wg.Go(func() { chain(&f[1], &f[2], b(0), b(2)) })
		wg.Go(func() { chain(&f[3], &f[4], b(0), b(5)); chain(&f[5], &f[6], b(5), b(3)) })
		wg.Go(func() { chain(&f[7], &f[8], b(0), b(4)) })
		f[0].run(b(0), b(1))
	case 5:
		wg.Go(func() { f[0].run(b(0), b(2)) })
		wg.Go(func() { f[3].run(b(0), b(4)) })
		chain(&f[1], &f[2], b(0), b(3))
	default:
		wg.Go(func() { f[0].run(b(0), b(2)) })
		wg.Go(func() { chain(&f[3], &f[4], b(0), b(4)) })
		chain(&f[1], &f[2], b(0), b(3))
	}
	wg.Wait()
}

func sat16(x float64) int16 {
	switch {
	case x >= 1:
		return math.MaxInt16
	case x >= -1:
		return int16(fp.Fcvtzs32(x * 32768))
	}
	return math.MinInt16
}

func clip16(x float64) int16 {
	if x < 1 {
		return int16(fp.Fcvtzs32(x * 32768))
	}
	return math.MaxInt16
}

func absMax(v []float64) float64 {
	m := 0.0
	for _, x := range v {
		m = maxAbs(m, x)
	}
	return m
}

func (s *section) entry(e []int16, start, count int) {
	seg := func(i int) []float64 { return s.bufs[i][start : start+count] }
	if s.stride == 3 {
		e[0], e[1], e[2] = clip16(absMax(seg(2))), clip16(absMax(seg(3))), clip16(absMax(seg(4)))
		return
	}
	if count == 0 {
		clear(e)
		e[0], e[1] = math.MinInt16, math.MaxInt16
		return
	}
	if s.stride == 5 {
		hi, lo := extremes(seg(0))
		e[0], e[1] = sat16(hi), sat16(lo)
		e[2], e[3], e[4] = clip16(absMax(seg(2))), clip16(absMax(seg(3))), clip16(absMax(seg(4)))
		return
	}
	b0, b1, b2, b3, b4 := seg(0), seg(1), seg(2), seg(3), seg(4)
	hi, lo := -math.MaxFloat64, math.MaxFloat64
	var p1, p2, p3, p4 float64
	var mid, high int
	for k := range count {
		v0, v2, v3, v4 := b0[k], b2[k], b3[k], b4[k]
		if v0 > hi {
			hi = v0
		}
		if v0 < lo {
			lo = v0
		}
		p1 = maxAbs(p1, b1[k])
		p2, p3, p4 = maxAbs(p2, v2), maxAbs(p3, v3), maxAbs(p4, v4)
		a, b, c := b2i(v2 < v3), b2i(v3 > v4), b2i(v2 < v4)
		mid += a & b
		high += a&^b | c&^a
	}
	low := count - mid - high
	share := func(peak float64, n int) int16 {
		if peak >= 1 {
			return math.MaxInt16
		}
		return int16(fp.Fcvtzs32(float64(float64(peak*32768)*float64(n)) / float64(count)))
	}
	e[0], e[1], e[2] = sat16(hi), sat16(lo), clip16(p1)
	e[3], e[4], e[5] = share(p2, low), share(p3, mid), share(p4, high)
}

func b2i(c bool) int {
	if c {
		return 1
	}
	return 0
}

func maxAbs(m, v float64) float64 {
	if v = math.Abs(v); v > m {
		return v
	}
	return m
}

func extremes(v []float64) (hi, lo float64) {
	hi, lo = -math.MaxFloat64, math.MaxFloat64
	for _, x := range v {
		if x > hi {
			hi = x
		}
		if x < lo {
			lo = x
		}
	}
	return hi, lo
}

type peakWindow struct {
	at  int
	val float32
}

// ! The +-12 ms running maximum of createWholeWaveData/createColorWaveData: it only rescans once the
// ! held peak leaves the window, and the rescan starts from the held value (ties move to the later index).
func (w *peakWindow) step(i, n int, field func(int) float32) {
	if w.at >= 0 && i <= w.at+12 {
		if i+12 < n {
			if v := field(i + 12); v >= w.val {
				w.val, w.at = v, i+12
			}
		}
		return
	}
	for k := max(i-12, 0); k <= i+12 && k < n; k++ {
		if v := field(k); v >= w.val {
			w.val, w.at = v, k
		}
	}
}

func smooth3(acc float32, i, n int, field func(int) float32) float32 {
	for k := max(i-1, 0); k < i+2 && k < n; k++ {
		acc = max(acc, field(k))
	}
	return acc
}

func (c *creator) whole() [][6]float32 {
	n := c.nms
	e := c.ms12
	f := func(j int) func(int) float32 { return func(i int) float32 { return float32(e[6*i+j]) } }
	type acc struct {
		hi, high, lo, lp, smooth float32
		win                      peakWindow
	}
	reset := func() acc { return acc{hi: -math.MaxFloat32, lo: math.MaxFloat32, win: peakWindow{at: -1}} }
	out := make([][6]float32, wholeLen)
	st := reset()
	o, carry := 0, 0
	for i := 0; o < wholeLen && i < n; i++ {
		st.win.step(i, n, f(3))
		st.smooth = smooth3(st.smooth, i, n, f(4))
		st.hi = max(st.hi, f(0)(i))
		st.lo = min(st.lo, f(1)(i))
		st.lp = max(st.lp, f(2)(i))
		st.high = max(st.high, f(5)(i))
		cur := [6]float32{st.hi, st.lo, st.lp, st.win.val, st.smooth, st.high}
		out[o] = cur
		if carry+wholeLen < n {
			carry += wholeLen
			continue
		}
		if o+1 >= wholeLen {
			break
		}
		carry += wholeLen - n
		o++
		for ; carry-n >= 0 && o < wholeLen; o++ {
			carry -= n
			out[o] = cur
		}
		if o < wholeLen {
			st = reset()
		}
	}
	return out
}

func previewBytes(cols [][6]float32) []byte {
	b := make([]byte, 0, 6*len(cols))
	for _, col := range cols {
		for _, v := range col {
			b = append(b, byte(fp.Fcvtzs32(float64(float32(v*128)*(1.0/32768)))))
		}
	}
	return b
}

func (c *creator) colorZoom() []uint16 {
	m, n := c.ncz, c.nms
	e := c.ms10
	f := func(j int) func(int) float32 { return func(i int) float32 { return float32(e[5*i+j]) } }
	hiA, loA, lowA, midA, highA := make([]float32, m), make([]float32, m), make([]float32, m), make([]float32, m), make([]float32, m)
	type acc struct {
		hi, high, lo, mid float32
		win               peakWindow
	}
	reset := func() acc { return acc{hi: -math.MaxFloat32, lo: math.MaxFloat32, win: peakWindow{at: -1}} }
	st := reset()
	peak := int32(0)
	height := func(o int) int32 {
		return min(fp.Fcvtzs32(float64(max(abs32(hiA[o]), abs32(loA[o])))), math.MaxInt16)
	}
	store := func(o int) { hiA[o], loA[o], lowA[o], midA[o], highA[o] = st.hi, st.lo, st.win.val, st.mid, st.high }
	o, carry := 0, 0
	for i := 0; o < m && i < n; i++ {
		h := max(height(o), peak)
		st.win.step(i, n, f(2))
		st.mid = smooth3(st.mid, i, n, f(3))
		st.hi = max(st.hi, f(0)(i))
		st.lo = min(st.lo, f(1)(i))
		st.high = max(st.high, f(4)(i))
		store(o)
		peak = int32(int16(h))
		carry += m
		if carry-n < 0 {
			continue
		}
		carry -= n
		o++
		for ; o < m && carry-n >= 0; o++ {
			carry -= n
			store(o)
		}
		if o < m {
			st = reset()
		}
	}
	heights := make([]int32, m)
	raw := make([]uint16, m)
	for k := range m {
		r, g, b := zoomColour(lowA[k], midA[k], highA[k])
		heights[k] = height(k)
		r3, g3, b3 := r>>5, g>>5, b>>5
		if r <= 31 && g <= 31 && b <= 31 {
			top := max(r, g, b)
			r3, g3, b3 = boolInt(r == top), boolInt(g == top), boolInt(b == top)
		}
		raw[k] = uint16(r3) | uint16(g3)<<3 | uint16(b3)<<6
	}
	if peak >= 1 {
		inv := 1 / float64(peak)
		for k := range m {
			v := fp.Frintz(float64(float64(heights[k])*32767.0) * inv)
			h := fp.Fcvtzs32(float64(float64(v*v) * f64(0x3e5f7d77e9c776bd)))
			raw[k] |= uint16(h&31) << 9
		}
	}
	return raw
}

func detailBytes(raw []uint16) []byte {
	out := make([]byte, 2*len(raw))
	for k, v := range raw {
		binary.BigEndian.PutUint16(out[2*k:], (v&7)<<13|(v>>3&7)<<10|(v>>6&7)<<7|(v>>9)<<2)
	}
	return out
}

func boolInt(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func zoomColour(low, mid, high float32) (r, g, b uint8) {
	top := max(low, high)
	if low < mid {
		top = max(mid, high)
	}
	if top == 0 {
		return 255, 255, 255
	}
	inv := 1 / top
	hb := max(min(float32(float32(high*255)*inv), 255), 0)
	lo := float32(float32(low*255) * inv)
	md := float32(float32(mid*255) * inv)
	if hb < 64 {
		t := float32(hb * -0.015625)
		u := float32(float32(md*math.Float32frombits(0x3aab5602)) * lo)
		t = fp.FMA32(t, u, u)
		lo -= t
		md -= t
	}
	w := min(max(lo, hb), 128)
	md = fp.FMA32(float32(md*math.Float32frombits(0xbb19999a)), w, md)
	bb := float32(hb * math.Float32frombits(0x3fa66666))
	clamp := func(v float32) uint8 { return uint8(fp.Fcvtzs32(float64(max(min(v, 255), 0)))) }
	return clamp(lo), clamp(md), clamp(bb)
}

func (c *creator) bandsWhole() ([]byte, [3]uint16) {
	n := c.nms
	e := c.ms6
	radius := [3]int{n / 1000, 2 * (n / 1000) / 3, n / 3000}
	var avg [3][wholeLen]float64
	var count [3]int
	var sum, peak [3]float64
	o, carry := 0, 0
	for i := 0; o < wholeLen; i++ {
		for k := range 3 {
			start := i
			if count[k] == 0 {
				count[k] = max(radius[k]-i, 0)
				start = max(i-radius[k], 0)
			}
			if start <= i && start < n {
				for j := start; j <= min(i, n-1); j++ {
					v := float64(e[3*j+k])
					sum[k] += v
					peak[k] = max(peak[k], v)
					count[k]++
				}
			}
		}
		var cur [3]float64
		for k := range 3 {
			cur[k] = sum[k] / float64(count[k])
			avg[k][o] = cur[k]
		}
		if carry+wholeLen-n < 0 {
			carry += wholeLen
			continue
		}
		carry += wholeLen - n
		if o >= wholeLen-1 {
			break
		}
		for {
			if carry-n < 0 {
				count, sum = [3]int{}, [3]float64{}
				o++
				break
			}
			carry -= n
			o++
			for k := range 3 {
				avg[k][o] = cur[k]
			}
			if o == wholeLen-1 {
				o++
				break
			}
		}
	}
	var total [3]float64
	for k := range 3 {
		total[k] = lanesSum(avg[k][:])
	}
	w := weights(total)
	m := 0.0
	for o := range wholeLen {
		m = max(m, fp.FMA(avg[2][o], w[2], fp.FMA(avg[1][o], w[1], float64(avg[0][o]*w[0]))))
	}
	gain := w
	if m > 0 {
		inv := 1 / m
		for k := range 3 {
			gain[k] = float64(float64(w[k]*32768) * inv)
		}
	}
	cosv := fp.Cos(float64(peak[2] * f64(0x3f1921fb54442d18)))
	spread := fp.Fmsub(cosv, 16384, 16384)
	limit := [3]float64{peak[0], peak[1], spread}
	ceil := [3]float64{3, 3, 5}
	var coef [3]uint16
	for k := range 3 {
		v := gain[k]
		if limit[k] > 0 {
			v = min(gain[k], 32768/limit[k])
		}
		x := float64(min(v, ceil[k]) * 100)
		if v < 0.8 {
			x = 80
		}
		coef[k] = uint16(fp.Fcvtzs32(x))
	}
	out := make([]byte, 3*wholeLen)
	for k := range 3 {
		scale := float64(min(max(gain[k], 0.8), ceil[k]) * (1.0 / 256))
		for o := range wholeLen {
			out[3*o+k] = byte(fp.Fcvtzs64(float64(avg[k][o] * scale)))
		}
	}
	return out, coef
}

// ! The NEON sum of create3BandsWholeWaveData: eight lanes, then ((l2 + l0) + l4) + l6 per half, then the pair.
func lanesSum(v []float64) float64 {
	var l [8]float64
	for i, x := range v {
		l[i%8] += x
	}
	var h [2]float64
	for j := range 2 {
		h[j] = ((l[2+j] + l[j]) + l[4+j]) + l[6+j]
	}
	return h[0] + h[1]
}

func weights(s [3]float64) [3]float64 {
	switch {
	case s[0] > 0 && s[1] > 0 && s[2] > 0:
		p21, p20, p10 := float64(s[2]*s[1]), float64(s[2]*s[0]), float64(s[1]*s[0])
		d := min(p10, p21)
		if p20 < p21 {
			d = min(p10, p20)
		}
		inv := 1 / d
		return [3]float64{float64(p21 * inv), float64(p20 * inv), float64(p10 * inv)}
	case s[0] > 0 && s[1] > 0:
		d := min(s[0], s[1])
		return [3]float64{s[1] / d, s[0] / d, 1}
	case s[0] > 0 && s[2] > 0:
		d := min(s[0], s[2])
		return [3]float64{s[2] / d, 1, s[0] / d}
	}
	w := [3]float64{1, 1, 1}
	if s[1] > 0 && s[2] > 0 {
		d := min(s[1], s[2])
		w[1], w[2] = s[2]/d, s[1]/d
	}
	return w
}

type follower struct {
	decay    float64
	field    int
	lookback int
	n        int
	val      float64
}

func (f *follower) step(e []int16, i int) {
	start := i
	if f.n == 0 {
		start = i - f.lookback
		f.val = 0
		if start >= 0 {
			f.val = float64(e[3*start+f.field])
		}
	}
	for k := start; k <= i; k++ {
		v := 0.0
		if k >= 0 {
			v = float64(e[3*k+f.field])
		}
		switch {
		case f.val < v:
			f.val = v
		case f.val > v:
			f.val = z64(fp.FMA(z64(f.val-v), f.decay, v))
		}
	}
	f.n += i + 1 - start
}

func (c *creator) bandsZoom(coef [3]uint16) []byte {
	m, n := c.ncz, c.nms
	e := c.ms6
	k := math.Float32frombits(0x3c23d70a)
	s0 := float64(float64(float32(float32(coef[0])*k)) * (1.0 / 256))
	s1 := float64(float64(float32(float32(coef[1])*k)) * (1.0 / 256))
	s2 := float64(float32(float32(coef[2]) * k))
	fs := [3]follower{
		{decay: f64(0x3fefae147ae147ae), field: 0, lookback: 300},
		{decay: f64(0x3fef5c28f5c28f5c), field: 1, lookback: 200},
		{decay: f64(0x3fef0a3d70a3d70a), field: 2, lookback: 100},
	}
	out := make([]byte, 3*m)
	o, carry := 0, 0
	for i := 0; o < m && i < n; i++ {
		for j := range fs {
			fs[j].step(e, i)
		}
		v0, v1, v2 := float64(c32(fs[0].val)), float64(c32(fs[1].val)), float64(c32(fs[2].val))
		cv := fp.Cos(float64(v2 * f64(0x3f1921fb54442d18)))
		px := [3]byte{
			byte(fp.Fcvtzs32(float64(s0 * v0))),
			byte(fp.Fcvtzs32(float64(s1 * v1))),
			byte(fp.Fcvtzs32(float64(fp.Fmsub(cv, 64, 64) * s2))),
		}
		copy(out[3*o:], px[:])
		carry += m
		if carry-n < 0 {
			continue
		}
		carry -= n
		o++
		for ; o < m && carry-n >= 0; o++ {
			carry -= n
			copy(out[3*o:], px[:])
		}
		if o < m {
			for j := range fs {
				fs[j].n, fs[j].val = 0, 0
			}
		}
	}
	return out
}
