package ba2

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const fltMax = float32(math.MaxFloat32)

var baseTbl = [9][3]float32{{500, 1276, 1.5}, {468, 1071, 1.25}, {923, 2142, 2.5}, {290, 638, 0.75},
	{320, 860, 1.0}, {290, 428, 0.5}, {666, 1714, 2.0}, {1500, 3333, 4.0}, {1125, 2580, 3.0}}
var compTbl = [9][3]float32{{1500, 3333, 4.0}, {923, 2142, 2.5}, {666, 1714, 2.0}, {500, 1276, 1.5},
	{468, 1071, 1.25}, {320, 860, 1.0}, {290, 638, 0.75}, {290, 428, 0.5}, {1125, 2580, 3.0}}

type peakInfo struct {
	iv, val float32
	pos     int32
}

type peakBuffer struct {
	band           int32
	c40            int32
	cap_, cnt, idx int32
	dev            float32
	flag           bool
	iv             float32
	pos48          uint64
	prev           uint64
	ring           [32]peakInfo
	val44          float32
}

type bandDetector struct {
	d38, d40, d48            uint64
	dec60                    int32
	dstep, minthr, step, thr float32
	dur, ph                  int32
	k28, k2c, k30            float32
	ma                       bool
	mabuf                    []float32
	maidx, malen             int32
	masum                    float32
	minint                   uint64
	peak                     float32
	pos58, t50               uint64
	ppos68, ppos70           uint64
	sr78                     uint64
	src                      int
	st                       int32
}

type iirFilter struct {
	c []iirStage
	s [4][4]float64
}

type SensorResult struct {
	Beats []BeatInfo
	Hist  [256]int32
}

type sensor struct {
	acc                             [6]float32
	bd                              [6]bandDetector
	blk, decim, frame, start, total int32
	buf                             [6][]float32
	ctr                             uint32
	dcnt                            int32
	hi, lo                          int32
	hist                            [256]int32
	iir                             [6]iirFilter
	nb                              int
	pb                              [6]peakBuffer
	v                               []BeatInfo
}

func tol04(x float32) float32 {
	d := float64(float64(x) * 0.04)
	if !(d <= 20.0) {
		d = 20.0
	}
	return float32(d)
}

func truncf(x float32) float32 { return float32(math.Trunc(float64(x))) }

func tblInRange(t [3]float32, iv float32) bool { return !(t[0] >= iv) && !(t[1] <= iv) }

// ! PeakBuffer::calcBeat_s @10119faec
func calcBeatS(pb *peakBuffer, iv float32, start int, f float32) (ret int, mean, devo float32, cnto int32) {
	if start > 8 {
		return -1, 0, 0, 0
	}
	i := start
	for {
		if i > 8 {
			return -1, 0, 0, 0
		}
		if tblInRange(baseTbl[i], iv) {
			break
		}
		i++
	}
	cp, cnt, idx := pb.cap_, pb.cnt, pb.idx
	w14 := idx + cp
	for {
		c6 := baseTbl[i][2]
		s5 := iv / c6
		tol := tol04(s5)
		var s7 float32
		if c6 < f {
			s7 = f
		} else {
			s7 = f + f
		}
		ret = i + 1
		k := int32(0)
		s17 := iv
		w2 := w14 - 2
		ok := false
		for {
			e := &pb.ring[(w14-1-k)%cp]
			s18 := e.iv
			j := 0
			matched := false
			var c19 float32
			for j <= 8 {
				jj := j
				for jj <= 8 && !tblInRange(compTbl[jj], s18) {
					jj++
				}
				if jj > 8 {
					break
				}
				c19 = compTbl[jj][2]
				d := abs32(s18/c19 - s5)
				j = jj + 1
				if d >= tol {
					continue
				}
				matched = true
				break
			}
			if !matched {
				break
			}
			s17 = s18 + s17
			c6 = c19 + c6
			if c6 == s7 {
				ok = true
				break
			}
			if c6 > s7 {
				if s7 <= f {
					break
				}
				if 16.0 <= float64(s7) {
					break
				}
				if float64(float64(f)*4.0) <= float64(c6) {
					break
				}
				if k+2 >= cnt {
					break
				}
				s7 = s7 + s7
				if !(k < 29) {
					break
				}
				k++
				w2 = w14 - 2 - k
				continue
			}
			if c6 >= s7 {
				break
			}
			if k > 28 {
				break
			}
			if k+2 >= cnt {
				break
			}
			k++
			w2--
		}
		if ok {
			m := s17 / s7
			dv := abs32(m - s5)
			w11 := k + 1
			t1 := tol04(m)
			inv := 1.0 / m
			for {
				x := pb.ring[w2%cp].iv
				q := float32(truncf(fp.FMA32(float32(x*4.0), inv, 0.5)) * 0.25)
				r := truncf(q + 0.5)
				if q > 2.5 {
					q = r
				}
				q = fp.Fminnm32(q, 4.0)
				d := abs32(x/q - m)
				if d >= t1 {
					return ret, m, dv, w11
				}
				w13 := w11 + 1
				if w11 > 28 || w11+2 >= pb.cnt {
					return ret, m, dv, w13
				}
				w2--
				w11 = w13
			}
		}

		if i >= 8 {
			return -1, 0, 0, 0
		}
		jn := i + 1
		for jn <= 8 && !tblInRange(baseTbl[jn], iv) {
			jn++
		}
		if jn > 8 {
			return -1, 0, 0, 0
		}
		i = jn
	}
}

// ! PeakBuffer::calcBeat @10119fa00
func calcBeat(pb *peakBuffer, iv float32) bool {
	r, mean, dev, cnt := calcBeatS(pb, iv, 0, 4.0)
	if r < 0 {
		return false
	}
	best := int32(0)
	found := false
	for {
		if mean >= 332.0 && best < cnt {
			pb.iv, pb.dev, pb.c40 = mean, dev, cnt
			found = true
			best = cnt
		}
		r, mean, dev, cnt = calcBeatS(pb, iv, r, 4.0)
		if r < 0 {
			return found
		}
	}
}

func (s *sensor) histMode() int32 {
	mode := int32(-1)
	if s.lo <= s.hi {
		mx := int32(0)
		for i := s.lo; i <= s.hi; i++ {
			if s.hist[i] > mx {
				mx, mode = s.hist[i], i
			}
		}
	}
	return mode
}

func far3(x, iv, t float32) bool {
	return abs32(x-iv) > t && abs32((x+x)-iv) > t && abs32(float32(x*0.5)-iv) > t
}

// ! BeatSensor::selectBand @101187b1c
func (s *sensor) selectBand() *peakBuffer {
	var best *peakBuffer
	bdev, biv := fltMax, float32(0)
	bidx := int32(0)
	for b := 0; b < s.nb; b++ {
		a := &s.pb[b]
		if !a.flag {
			continue
		}
		iv := a.iv
		bi := fp.Fcvtzs32(float64(60000.0/iv + 0.5))
		dev := a.dev
		w := fp.Fcvtzs32(float64(4.0 / (dev + 1.0)))
		if !(w > 1) {
			w = 1
		}
		if bi < 0 || bi > 255 {
			continue
		}
		s.hist[bi] += w
		if s.lo > bi {
			s.lo = bi
		}
		if s.hi < bi {
			s.hi = bi
		}
		if !(dev >= bdev) {
			bdev, bidx, biv, best = dev, bi, iv, a
		}
	}
	mode := s.histMode()
	if best == nil {
		return nil
	}
	miv := 60000.0 / float32(mode)
	if mode < 1 {
		if mode < 0 {
			return nil
		}
		mode = 0
	} else {
		tol := tol04(biv)
		if !(abs32(miv-biv) <= tol) {
			for {
				if !(abs32((miv+miv)-biv) > tol && abs32(float32(miv*0.5)-biv) > tol) {
					break
				}
				if s.hist[bidx] < 3 {
					return nil
				}
				olo, ohi := s.lo, s.hi
				s.lo, s.hi = 200, 40
				if olo > ohi {
					return nil
				}
				for i := olo; i <= ohi; i++ {
					x := 60000.0 / float32(i)
					if far3(x, biv, tol) {
						s.hist[i] = 0
					} else if s.hist[i] != 0 {
						if i < s.lo {
							s.lo = i
						}
						if i > s.hi {
							s.hi = i
						}
					}
				}
				if s.lo > s.hi {
					return nil
				}
				mode = s.histMode()
				miv = 60000.0 / float32(mode)
				if mode <= 0 {
					if mode < 0 {
						return nil
					}
					mode = 0
					break
				}
				if !(abs32(miv-biv) > tol) {
					break
				}
			}
		}
	}

	if s.hist[mode] < 3 {
		return nil
	}
	for b := 0; b < s.nb; b++ {
		a := &s.pb[b]
		if !a.flag {
			continue
		}
		iv := a.iv
		if far3(miv, iv, tol04(iv)) {
			a.flag = false
		}
	}
	return best
}

// ! BeatListSignal::changeStat @101186de4
func (s *sensor) changeStat(iv float32, pb *peakBuffer) {
	c := pb.c40
	s.ctr += uint32(c + 2)
	if c < -1 {
		s.ctr = (s.ctr + 0x100) & 0xffffff00
		return
	}
	b27 := fp.Fcvtzs32(float64(600000.0/iv + 0.5))
	b28 := 2 * b27
	tol := tol04(iv)
	inv := 1.0 / iv
	for k := c + 1; k >= 0; k-- {
		ri := ((pb.idx + ^k) + pb.cap_) % pb.cap_
		e := &pb.ring[ri]
		q := float32(truncf(fp.FMA32(float32(e.iv*4.0), inv, 0.5)) * 0.25)
		ub := len(s.v)
		for ub >= 1 && s.v[ub-1].Pos > e.pos {
			ub--
		}
		at := ub
		skip := false
		if ub >= 1 {
			for j := ub - 1; j >= 0; j-- {
				if s.v[j].Pos != e.pos {
					at = ub
					break
				}
				s0 := s.v[j].Iv
				b13 := fp.Fcvtzs32(float64(600000.0/s0 + 0.5))
				dup := b13 == b27 || 2*b13 == b27 || b28 == b13
				if !dup {
					dup = far3(s0, iv, tol)
				}
				if dup {
					if s.ctr&0xff <= uint32(s.v[j].C)&0xff {
						skip = true
						break
					}
					s.v = append(s.v[:j], s.v[j+1:]...)
					at = ub - 1
					break
				}
			}
		} else {
			at = 0
		}
		if skip {
			continue
		}
		bi := BeatInfo{Band: pb.band, C: int32(s.ctr), F4: q, Iv: iv, Pos: e.pos}
		s.v = append(s.v, BeatInfo{})
		copy(s.v[at+1:], s.v[at:])
		s.v[at] = bi
	}
	s.ctr = (s.ctr + 0x100) & 0xffffff00
}

func (f *iirFilter) run(in []float32, out []float32) {
	switch len(f.c) {
	case 2:
		run2(&f.c[0], &f.c[1], &f.s[0], &f.s[1], in, out)
	case 4:
		run4(f, in, out)
	default:
		panic("ba2: unsupported IIR stage count")
	}
}

type iirState = [4]float64

type biq struct{ a1, a2, b0, b1, b2, x1, x2, y1, y2 float64 }

func (q *biq) step(x float64) float64 {
	t := float64(x * q.b0)
	t = fp.FMA(q.x1, q.b1, t)
	t = fp.FMA(q.x2, q.b2, t)
	u := float64(q.y1 * q.a1)
	u = fp.FMA(q.y2, q.a2, u)
	y := t - u
	q.x2, q.x1, q.y2, q.y1 = q.x1, x, q.y1, y
	return y
}

func load(c *iirStage, s *iirState) biq {
	return biq{a1: c[4], a2: c[5], b0: c[0], b1: c[1], b2: c[2], x1: s[1], x2: s[0], y1: s[3], y2: s[2]}
}

func (q *biq) store(s *iirState) { s[0], s[1], s[2], s[3] = q.x2, q.x1, q.y2, q.y1 }

func run4(f *iirFilter, in, out []float32) {
	a, b, c, d := load(&f.c[0], &f.s[0]), load(&f.c[1], &f.s[1]), load(&f.c[2], &f.s[2]), load(&f.c[3], &f.s[3])
	out = out[:len(in)]
	for i, xf := range in {
		out[i] = float32(d.step(c.step(b.step(a.step(float64(xf))))))
	}
	a.store(&f.s[0])
	b.store(&f.s[1])
	c.store(&f.s[2])
	d.store(&f.s[3])
}

func run2(c0, c1 *iirStage, s0, s1 *iirState, in, out []float32) {
	p0, p1, p2, p4, p5 := c0[0], c0[1], c0[2], c0[4], c0[5]
	q0, q1, q2, q4, q5 := c1[0], c1[1], c1[2], c1[4], c1[5]
	ax2, ax1, ay2, ay1 := s0[0], s0[1], s0[2], s0[3]
	bx2, bx1, by2, by1 := s1[0], s1[1], s1[2], s1[3]
	out = out[:len(in)]
	for i, xf := range in {
		x := float64(xf)
		t := float64(x * p0)
		t = fp.FMA(ax1, p1, t)
		t = fp.FMA(ax2, p2, t)
		u := float64(ay1 * p4)
		u = fp.FMA(ay2, p5, u)
		y := t - u
		ax2, ax1, ay2, ay1 = ax1, x, ay1, y
		t = float64(y * q0)
		t = fp.FMA(bx1, q1, t)
		t = fp.FMA(bx2, q2, t)
		u = float64(by1 * q4)
		u = fp.FMA(by2, q5, u)
		z := t - u
		bx2, bx1, by2, by1 = bx1, y, by1, z
		out[i] = float32(z)
	}
	s0[0], s0[1], s0[2], s0[3] = ax2, ax1, ay2, ay1
	s1[0], s1[1], s1[2], s1[3] = bx2, bx1, by2, by1
}

// ! BeatSensor::put @1011877a0..1011879f4
func (s *sensor) cell(b int, v float32) {
	A, B := &s.pb[b], &s.bd[b]
	A.flag = false
	pos := B.pos58 + uint64(int64(B.dec60))
	B.pos58 = pos
	thr := B.thr - B.dstep
	B.thr = thr
	if B.st == 1 {
		var ref uint64
		if B.peak >= v {
			ref = B.ppos70
		} else {
			B.ppos68, B.ppos70, B.peak = pos, pos, v
			B.thr = float32(B.k28 * v)
			B.ph, B.dur, B.step, B.dstep, B.t50 = 0, int32(B.d38), 0, 0, pos
			ref = pos
		}
		if pos-ref < B.minint {
			return
		}

		B.st = 0
		prev := A.prev
		A.prev = B.ppos68
		ivf := float32(0)
		if prev != 0 {
			d := float32(float32(B.ppos68-prev) * 1000.0)
			ivf = d / float32(B.sr78)
			A.iv = ivf
			A.flag = calcBeat(A, ivf)
		}
		if A.cnt < A.cap_ {
			A.cnt++
		}
		A.ring[A.idx] = peakInfo{iv: ivf, pos: int32(uint32(B.ppos68)), val: B.peak}
		A.idx = (A.idx + 1) % A.cap_
		if A.flag {
			A.val44, A.pos48 = B.peak, B.ppos68
		}
		return
	}
	if B.st != 0 {
		return
	}
	if !(thr >= B.minthr) {
		thr = B.minthr
		B.thr = thr
	}
	if !(B.dur >= int32(uint32(pos))-int32(uint32(B.t50))) {
		var x12 uint64
		var s2 float32
		doit := true
		switch B.ph {
		case 0:
			B.ph = 1
			x12 = B.d40
			B.dur = int32(x12)
			s2 = float32(B.k2c * B.peak)
		case 1:
			x12 = B.d48
			B.dur = int32(x12)
			s2 = float32(B.k30 * thr)
		default:
			doit = false
		}
		if doit {
			s2 = thr - s2
			s2 = s2 / float32(x12)
			B.step = s2
			B.dstep = float32(s2 * float32(B.dec60))
			B.t50 = pos
		}
	}
	if thr > v {
		return
	}
	B.ppos68, B.ppos70, B.peak = pos, pos, v
	B.thr = float32(B.k28 * v)
	B.dur, B.ph, B.step, B.dstep, B.t50, B.st = int32(B.d38), 0, 0, 0, pos, 1
}

// ! BeatSensor::put @101187478
func (s *sensor) put(in []float32) {
	n := int32(len(in))
	for n > 0 {
		if s.frame >= s.total {
			return
		}
		m := min(s.blk, n)
		for b := 0; b < s.nb; b++ {
			B := &s.bd[b]
			x := s.buf[b][:m]
			if B.src >= 0 {
				copy(x, s.buf[B.src][:m])
			} else {
				s.iir[b].run(in[:m], x)
				for i, v := range x {
					x[i] = abs32(v)
				}
			}
			if B.ma && m >= 1 {
				inv := 1.0 / float32(B.malen)
				for i, xi := range x {
					sum := B.masum + (xi - B.mabuf[B.maidx])
					B.masum = sum
					y := fp.FMA32(-sum, inv, xi)
					if !(y > 0) {
						y = 0
					}
					B.mabuf[B.maidx] = xi
					B.maidx = (B.maidx + 1) % B.malen
					x[i] = y
				}
			}
		}
		n -= m
		for j := int32(0); j < m; j++ {
			s.frame++
			if s.frame < s.start {
				continue
			}
			if s.frame >= s.total {
				break
			}
			for b := 0; b < s.nb; b++ {
				s.acc[b] = s.acc[b] + s.buf[b][j]
			}
			s.dcnt++
			if s.dcnt < s.decim {
				continue
			}
			s.dcnt = 0
			for b := 0; b < s.nb; b++ {
				v := s.acc[b] / float32(s.decim)
				s.acc[b] = 0
				s.cell(b, v)
			}
			if s.selectBand() != nil {
				for b := 0; b < s.nb; b++ {
					if s.pb[b].flag {
						s.changeStat(s.pb[b].iv, &s.pb[b])
					}
				}
			}
		}
		in = in[m:]
	}
}

// ! BeatSensor::create @10119fffc
func BeatSensor(mono []float32, sr, total int32) SensorResult {
	s := &sensor{blk: sr / 75, decim: 8, hi: 40, lo: 200, nb: 6, start: 0, total: total}
	ablk := uba.AnalyzerBlockLen(sr)
	bl := int(max(s.blk, ablk))
	srf := float32(sr)
	filt := bandFilters(sr)
	for b := 0; b < s.nb; b++ {
		A, B := &s.pb[b], &s.bd[b]
		A.band, A.cap_, A.dev = int32(b), 32, fltMax
		B.minthr = math.Float32frombits(0x3a83126f)
		B.thr = B.minthr
		B.k28, B.k2c, B.k30 = 0.75, 0.5, 0.5
		B.d38 = uint64(float32(srf * math.Float32frombits(0x3fd9999a)))
		B.d40 = uint64(float32(srf * math.Float32frombits(0x3fa66666)))
		B.d48 = B.d40
		B.sr78 = uint64(int64(sr))
		B.minint = uint64(float32(float32(B.sr78) * math.Float32frombits(0x3e947ae2)))
		B.dec60, B.src = 8, -1
		s.iir[b].c = filt[b]
		s.buf[b] = make([]float32, bl)
	}

	maLen := func(k uint32) int32 {
		v := fp.Fcvtzs32(float64(fp.FMA32(float32(s.bd[4].sr78), math.Float32frombits(k), 0.5)))
		return max(v, 2)
	}
	s.bd[4].src, s.bd[4].ma, s.bd[4].malen = 0, true, maLen(0x3a83126f)
	s.bd[5].src, s.bd[5].ma, s.bd[5].malen = 3, true, maLen(0x3951b718)
	s.bd[4].mabuf = make([]float32, s.bd[4].malen)
	s.bd[5].mabuf = make([]float32, s.bd[5].malen)
	n := int32(len(mono))
	for p := int32(0); p < n; p += ablk {
		m := min(n-p, ablk)
		s.put(mono[p : p+m])
	}
	return SensorResult{Beats: s.v, Hist: s.hist}
}
