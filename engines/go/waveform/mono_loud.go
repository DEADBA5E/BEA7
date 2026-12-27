package waveform

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

const (
	dotsN    = 100
	floor900 = float32(327.68)
	floorPD  = float32(0.01)
	loudN    = 400
	peakCap  = 36000
)

var (
	decayF   = math.Float32frombits(0x3f7e6baa)
	decayK   = math.Float64frombits(0x3f87c6f8c751f177)
	floorPDd = math.Float64frombits(0x3f847ae147ae147b)
	kSnare   = math.Float32frombits(0x3f28f5c3)
	longK    = math.Float64frombits(0x3ffb6c8b43958106)
	min900   = math.Nextafter32(floor900, 1000)
	minPD    = math.Nextafter32(floorPD, 1)
)

// ! LoudViewMaker::peak (0x18 bytes): PeakDetect's level at +0, PeakDetect900's at +4, two sample counts.
type peak struct {
	a, b    int64
	v, v900 float32
}

type detector struct {
	blocks int64
	count  int64
	done   int32
	idx    int32
	onset  bool
}

// ! What the bookkeeping of one block needs from the detectors of the three bands.
type blockResult struct {
	cnt, cnt900   int64
	done, done900 int32
	onset         bool
}

// ! One 400-step envelope (+0x190, +0x1a8, +0x1c0) built from a band's PeakDetect peaks.
type envelope struct {
	acc    float32
	arr    [loudN + 2]float32
	cursor int64
	k      int64
	last   int64
	tm     float32
}

// ! One 100-step dots track (+0x1d8, +0x200) built from a band's PeakDetect900 peaks.
type dotsTrack struct {
	arr    [dotsN]int64
	carry  int64
	cursor int64
	k      int64
}

type bandDB struct{ hi, lo, mid int32 }

// ! LoudViewMaker (Analyzer+0x700), see doc/spec/15-waveform-mono.md.
type loudMaker struct {
	blk          int64
	decayN       int64
	dots         [2]dotsTrack
	dotsDone     int64
	dotsH        [dotsN]float32
	env          [3]envelope
	frame        int64
	inv          float32
	level        [loudN + 1]float32
	levelK       int64
	levelLast    float32
	levelLate    int32
	levelLateIdx int64
	levelPend    int32
	long         float64
	loudDB       [loudN]bandDB
	loudDone     int64
	loudH        [loudN]float32
	meanCount    int32
	meanSum      float32
	pd           [3]detector
	pd900        [3]detector
	peaks        [3][]peak
	q100         int64
	short        float64
	step         float32
	total        int64
}

func newLoudMaker(sr, total int) *loudMaker {
	blk := int64(sr / 75)
	m := &loudMaker{blk: blk, total: int64(total)}
	srd := float64(sr)
	m.long, m.short = float64(srd*longK), float64(srd*0.32)
	m.decayN = int64(fp.Fcvtzs32(float64(srd * decayK)))
	q := int64(total) / blk
	m.q100 = q / 100
	if uint64(q+99) < 199 {
		m.q100 = 1
	}
	ceil := float32(math.Ceil(float64(float32(int64(total)) / float32(blk))))
	m.step = ceil * math.Float32frombits(0x3ba3d70a)
	m.inv = 1 / ceil
	for i := range m.peaks {
		m.peaks[i] = make([]peak, peakCap)
		m.peaks[i][0] = peak{v: floorPD, v900: floorPD}
	}
	return m
}

// ! The index in a block of the track's last sample, when it is there.
func (m *loudMaker) lastSample(d *detector) int64 { return m.total - 1 - d.blocks*m.blk }

// ! The number of leading samples of x below thr.
func below(x []float32, thr float32) int64 {
	i := 0
	for ; i+8 <= len(x); i += 8 {
		w := (*[8]float32)(x[i:])
		if max(w[0], w[1], w[2], w[3], w[4], w[5], w[6], w[7]) >= thr {
			break
		}
	}
	for i < len(x) && x[i] < thr {
		i++
	}
	return int64(i)
}

// ! PeakDetect @10119f368
func (m *loudMaker) peakDetect(x []float32, p []peak, d *detector, typ int) int64 {
	n := int64(len(x))
	k := float32(0.75)
	if typ == 2 {
		k = kSnare
	}
	i, c := int64(d.idx), d.count
	cur := float32(0.75)
	if i < 1 {
		cur = p[0].v
	} else if i < peakCap {
		cur = p[i].v
	}
	var dec int64
	last, long := m.lastSample(d), int64(m.long)
	for j := int64(0); j < n; j++ {
		// ! A run of samples under the level a peak needs only counts and decays, so it is taken at once, up to
		// ! the sample that decays the level or ends the track.
		if p[0].v != floorPD {
			thr := cur * k
			if !(float64(cur) > floorPDd) {
				thr = minPD
			}
			if x[j] < thr {
				held := max(long-c, 0)
				end := j + m.decayN - dec - 1
				if held > 0 {
					end = j + held + m.decayN - 1
				}
				end = min(end, n)
				if last >= j {
					end = min(end, last)
				}
				if s := below(x[j:max(end, j)], thr); s > 0 {
					switch {
					case held >= s:
						dec = 0
					case held > 0:
						dec = s - held
					default:
						dec += s
					}
					c += s
					j += s - 1
					continue
				}
			}
		}
		c++
		v := x[j]
		switch {
		case p[0].v == floorPD:
			if float64(v) <= floorPDd {
				break
			}
			p[0].v, p[0].a, p[0].b = v, c, 0
			c = 0
			if typ == 0 {
				d.onset = true
			}
			i, cur = 1, v
		case (float64(cur) > floorPDd && v >= cur*k) || (float64(cur) <= floorPDd && float64(v) >= floorPDd):
			if !(m.short <= float64(c)) {
				if v <= cur {
					break
				}
				if i < peakCap {
					p[i].b = c
				}
				cur = v
				break
			}
			if i < peakCap {
				p[i].a = c
			}
			if typ == 0 {
				d.onset = true
			}
			if i < 1 {
				return 0
			}
			if i <= peakCap {
				p[i-1].v = cur
			}
			c, dec, cur = 0, 0, v
			i++
		case m.long >= float64(c):
			dec = 0
		default:
			if dec++; dec < m.decayN {
				break
			}
			dec = 0
			if cur *= decayF; !(float64(cur) > floorPDd) {
				cur = floorPD
			}
		}
		if j == last {
			if i < peakCap {
				p[i].v, p[i].a = cur, c
			}
			i++
			d.done = 1
		}
	}
	if i < peakCap {
		p[i].v = cur
	}
	d.count, d.idx = c, int32(i)
	d.blocks++
	return i
}

// ! PeakDetect900 @10119f69c: the running maximum is judged every fourth sample.
func (m *loudMaker) peakDetect900(x []float32, p []peak, d *detector, typ int) int64 {
	n := int64(len(x))
	k := float32(0.75)
	if typ == 2 {
		k = kSnare
	}
	i, c := int64(d.idx), d.count
	var cur float32
	if i < 1 {
		cur = p[0].v900
	} else if i < peakCap {
		cur = p[i].v900
	}
	var dec int64
	var acc float32
	last, long := m.lastSample(d), int64(m.long)
	for j := int64(0); j < n; j++ {
		// ! As in peakDetect. Samples under the threshold cannot matter to a later judgment, so acc can skip them.
		thr := min900
		if p[0].v900 != floorPD && cur > floor900 {
			thr = cur * k
		} else if p[0].v900 != floorPD {
			thr = floor900
		}
		if x[j] < thr && acc < thr {
			end := n
			// ! The judged samples are those whose count is a multiple of 4; the ones past long add 4 to dec.
			held := max(long/4-c/4, 0)
			if p[0].v900 != floorPD {
				left := m.decayN - dec
				if held > 0 {
					left = m.decayN
				}
				decay := (max(c, long)/4 + max((left+3)/4, 1)) * 4
				end = min(end, j+decay-c-1)
			}
			if last >= j {
				end = min(end, last)
			}
			if s := below(x[j:max(end, j)], thr); s > 0 {
				if p[0].v900 != floorPD {
					if held > 0 && (c+s)/4 > c/4 {
						dec = 0
					}
					dec += max((c+s)/4-max(c, long)/4, 0) * 4
				}
				c += s
				j += s - 1
				continue
			}
		}
		c++
		v := fp.Fmaxnm32(x[j], acc)
		if c&3 != 0 && !(m.blk > n && j == last) {
			acc = v
			continue
		}
		nv := cur
		switch {
		case p[0].v900 == floorPD:
			if v > floor900 {
				c = 0
				p[0].v900 = v
				i, nv = 1, v
			}
		case (cur > floor900 && v >= cur*k) || (cur <= floor900 && v >= floor900):
			if !(m.short <= float64(c)) {
				if v > cur {
					nv = v
				}
				break
			}
			if i < peakCap {
				p[i].v900 = cur
			}
			c, dec, nv = 0, 0, v
			i++
		case m.long >= float64(c):
			dec = 0
		default:
			if dec += 4; dec >= m.decayN {
				dec = 0
				nv = fp.Fmaxnm32(cur*decayF, floor900)
			}
		}
		acc = 0
		if j == last {
			if i < peakCap {
				p[i].v900 = nv
			}
			i++
			d.done = 1
		}
		cur = nv
	}
	if i < peakCap {
		p[i].v900 = cur
	}
	d.count, d.idx = c, int32(i)
	d.blocks++
	return i
}

// ! The NEON |x| sum of analyzePeak @10119de74: 4 accumulators of 4 lanes for 16-wide chunks, then a scalar tail.
func sumAbs(x []float32, s float32) float32 {
	v := len(x) &^ 15
	if v > 0 {
		var a, b, c, d [4]float32
		a[0] = s
		for i := 0; i < v; i += 16 {
			for l := range 4 {
				a[l] += abs32(x[i+l])
				b[l] += abs32(x[i+4+l])
				c[l] += abs32(x[i+8+l])
				d[l] += abs32(x[i+12+l])
			}
		}
		var t [4]float32
		for l := range 4 {
			t[l] = d[l] + (c[l] + (b[l] + a[l]))
		}
		s = (t[0] + t[1]) + (t[2] + t[3])
	}
	for _, y := range x[v:] {
		s = abs32(y) + s
	}
	return s
}

func abs32(x float32) float32 { return math.Float32frombits(math.Float32bits(x) &^ (1 << 31)) }

// ! The band halves of analyzePeak @10119d9c0 for consecutive Analyzer blocks of one band, x = 32768·|band|.
// ! Bands are independent, so they run concurrently; peaks the bookkeeping reads are final by then.
func (m *loudMaker) detect(g int, x []float32, out []blockResult) {
	blk := int(m.blk)
	for k := range out {
		b := x[k*blk : min((k+1)*blk, len(x))]
		r := &out[k]
		r.cnt = m.peakDetect(b, m.peaks[g], &m.pd[g], g)
		r.done, r.onset = m.pd[g].done, m.pd[g].onset
		m.pd[g].onset = false
		if g < 2 {
			r.cnt900 = m.peakDetect900(b, m.peaks[g], &m.pd900[g], g)
			r.done900 = m.pd900[g].done
		}
	}
}

// ! The rest of analyzePeak for one block, x = 32768·mono.
func (m *loudMaker) account(x []float32, lo, md, hi *blockResult) {
	m.frame++
	sum := sumAbs(x, m.meanSum)
	m.meanCount++
	var mean float32
	emit := false
	if m.meanCount > 8 || lo.onset {
		mean = sum / float32(int32(m.blk)*m.meanCount)
		if m.levelPend == 1 {
			m.levelLate, m.levelPend = 1, 0
		}
		if lo.onset {
			m.levelPend = 1
		}
		m.meanCount, sum, emit = 0, 0, true
	}
	m.meanSum = sum
	m.updateLevel(emit, mean, lo.done == 1)
	for g, r := range [3]*blockResult{lo, md, hi} {
		m.updateEnvelope(&m.env[g], m.peaks[g], r.cnt, r.done)
	}
	m.renderLoud(lo.done == 1 && md.done == 1 && hi.done == 1)
	for g, r := range [2]*blockResult{lo, md} {
		m.updateDots(&m.dots[g], m.peaks[g], r.cnt900, r.done900)
	}
	m.renderDots(lo.done900 == 1 && md.done900 == 1)
}

// ! The mean |mono| level per 400th of the track (+0x250).
func (m *loudMaker) updateLevel(emit bool, mean float32, done bool) {
	t := fp.Fcvtzs64(float64(float32(float32(float32(m.frame)*400) * m.inv)))
	t = min(t, loudN-1)
	if done {
		t = loudN
	}
	k := m.levelK
	m.level[k] = m.levelLast
	if t > k {
		m.level[k] = float32(m.levelLast*15000) * m.inv
		for ; k < t; k++ {
			if k < loudN-1 {
				m.level[k+1] = 0
			}
		}
	}
	if emit && k < loudN {
		if m.levelLate == 1 {
			v := mean
			if k != m.levelLateIdx {
				v = float32(mean*15000) * m.inv
			}
			m.level[m.levelLateIdx] += v
		} else {
			m.level[k] += mean
			m.levelLateIdx = k
		}
		m.levelLate = 0
	}
	if k < loudN {
		m.levelLast = m.level[k]
	}
	m.levelK = k
}

// ! Peaks of a band summed per 200th of the track (a pair of entries), flushed when the block time
// ! since the last flush reaches the step.
func (m *loudMaker) updateEnvelope(e *envelope, p []peak, cnt int64, done int32) {
	if e.k >= loudN {
		return
	}
	end := cnt - 1
	if done == 1 {
		end = cnt
	} else if e.cursor >= end {
		return
	}
	k, acc := e.k, e.acc
	e.arr[k] = acc
	tm := e.tm + float32(m.frame-e.last)
	for j := e.cursor; j < end; j++ {
		if tm >= m.step {
			if k >= loudN {
				e.last, e.tm, e.k, e.cursor = m.frame, tm, k, end
				return
			}
			acc = float32(acc*7500) * m.inv
			e.arr[k], e.arr[k+1] = acc, acc
			k2 := k + 2
			tm -= m.step
			over := k > loudN-3
			if tm >= m.step && !over {
				for {
					e.arr[k2], e.arr[k2+1] = 0, 0
					next := k2 + 2
					tm -= m.step
					over = k2 > loudN-3
					if tm < m.step {
						k2 = next
						break
					}
					more := k2 < loudN-2
					k2 = next
					if !more {
						break
					}
				}
			}
			k = k2
			if over {
				e.last, e.tm, e.k, e.cursor = m.frame, tm, k, end
				return
			}
			e.arr[k], acc = 0, 0
		}
		if !(done == 1 && j == end-1) && k < loudN && j < peakCap {
			acc += float32(math.Trunc(float64(p[j].v)))
			e.arr[k] = acc
		}
	}
	e.last = m.frame
	if k < loudN {
		e.acc = acc
	}
	e.tm, e.k, e.cursor = tm, k, end
}

func loudDB(x float32) int32 {
	if !(x > 0) {
		return 0
	}
	d := float32(float64(fp.Log10(float64(float64(x)*0x1p-15))*20)) + 30.5
	switch {
	case d > 30:
		d = 30
	case !(d > 0):
		d = 0
	}
	return fp.Fcvtzs32(float64(d))
}

func (m *loudMaker) renderLoud(done bool) {
	upto := min(m.levelK, m.env[0].k, m.env[1].k, m.env[2].k)
	if done {
		upto = loudN
	}
	for i := m.loudDone; i < upto; i++ {
		b0 := m.env[0].arr[i]
		m.loudDB[i] = bandDB{hi: loudDB(m.env[2].arr[i]), lo: loudDB(b0 * 0.5), mid: loudDB(m.env[1].arr[i] * 0.25)}
		m.loudH[i] = fp.Fminnm32(fp.FMA32(b0*0.75, 0x1p-15, 0.25), 1) * m.level[i]
	}
	m.loudDone = max(m.loudDone, upto)
}

// ! The first newly finished PeakDetect900 peak per block, summed per 100th of the track.
func (m *loudMaker) updateDots(t *dotsTrack, p []peak, cnt int64, done int32) {
	if t.k >= dotsN {
		return
	}
	k := t.k
	var s int64
	if m.q100 != 0 {
		s = m.frame / m.q100
	}
	s = min(s, dotsN-1)
	if done == 1 {
		s = dotsN
	}
	t.arr[k] = t.carry
	if s > k {
		var v int64
		if q := m.q100 * 2; q != 0 {
			v = t.carry * 75 / q
		}
		t.arr[k] = v
		for ; k < s; k++ {
			if k < dotsN-1 {
				t.arr[k+1] = 0
			}
		}
	}
	if t.cursor == cnt || m.frame < 51 || cnt <= t.cursor || k >= dotsN {
		if k >= dotsN {
			t.k, t.cursor = k, cnt
			return
		}
	} else if t.cursor < peakCap {
		t.arr[k] += fp.Fcvtzs64(float64(p[t.cursor].v900))
	}
	t.carry = t.arr[k]
	t.k, t.cursor = k, cnt
}

func (m *loudMaker) renderDots(done bool) {
	upto := min(m.dots[0].k, m.dots[1].k)
	if done {
		upto = dotsN
	}
	for i := m.dotsDone; i < upto; i++ {
		x, y := m.dots[0].arr[i], m.dots[1].arr[i]
		switch {
		case x != 0:
			m.dotsH[i] = float32(x)
		case y != 0:
			m.dotsH[i] = 1
		default:
			m.dotsH[i] = 0
		}
	}
	m.dotsDone = max(m.dotsDone, upto)
}

// ! analyzeLoudColor @10119f94c
func (b bandDB) color() uint8 {
	d := b.mid - b.hi
	switch {
	case b.lo < 14:
		if d < 4 {
			return 5
		}
		return 4
	case d < 0:
		if b.lo > b.hi {
			return 2
		}
		return 3
	case b.lo > b.mid:
		return 0
	}
	return 1
}
