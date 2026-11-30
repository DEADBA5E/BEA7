package phrase

import (
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

type stageC struct {
	beatPos, segBars, segBeatPos, segFirstMs, segment int
	beatSec, bpm, prevLowPeak, segTime, time          float64
	beats2, beats32, beats8                           []int
	buf2, buf32, buf8                                 []float64
	c                                                 *consts
	db500a, db500b, db5a, db5b                        cfilter
	done, introCols, introFirst, nonzero              int
	enough                                            bool
	f                                                 *features
	fed, n2, n32, n8, nb, state, total                int
	hp10, hpA, hpB, hpC, hpD                          cfilter
	hpf, rs32, rs8                                    decimator
	ie                                                ieState

	ll150, ll5, lp100, lp40a, lp40b, lp40c, lp40d, lpk100, lpk5 cfilter
	ml5, ml500, mp10, mpA, mpB, mpC, mpD                        cfilter
	rp                                                          rpHP
	rp2                                                         rp2HP
}

func zf(n int) []float64 { return make([]float64, max(n, 0)) }
func zu(n int) []uint8   { return make([]uint8, max(n, 0)) }

func (s *stageC) beatsFX(firstms int) {
	t := 60.0 / s.bpm
	fm := float64(float64(firstms) * 0.001)
	tot := float64(s.total)
	type rr struct {
		n, off, per float64
		nb          int
	}
	var res [3]rr
	for i, p := range [3][2]float64{{tot / 2, s.c.fs2}, {tot / 8, s.c.fs8}, {tot / 32, s.c.fs32}} {
		per := float64(t * p[1])
		off := fp.Frintz(fp.FMA(fm, p[1], 0.5))
		res[i] = rr{n: p[0], nb: cvt((p[0] - off) / per), off: off, per: per}
	}
	nb := min(res[0].nb, res[1].nb, res[2].nb)
	s.nb = nb
	var arrs [3][]int
	for i, r := range res {
		b0 := r.off + 1.5
		a := make([]int, max(nb+1, 0))
		for k := range a {
			a[k] = cvt(fp.FMA(r.per, float64(k), b0))
		}
		if nb >= 1 && a[nb-1] > cvt(r.n) {
			a[nb-1] = cvt(r.n)
		}
		arrs[i] = a
	}
	s.beats2, s.beats8, s.beats32 = arrs[0], arrs[1], arrs[2]
}

func newStageC(c *consts, f *features) *stageC {
	bpm, firstms, beatpos := f.BPM, f.FirstMs, f.BeatPos
	s := &stageC{bpm: bpm, c: c, f: f, total: f.Total}
	s.hpf = decimator{M: 2, f: c.hpf}
	s.rs8 = decimator{M: 8, f: c.rs8}
	s.rs32 = decimator{M: 32, f: c.rs32}
	s.beatSec = 60.0 / bpm
	s.segment = 1
	s.beatsFX(firstms)
	nb := s.nb
	s.enough = nb-beatpos > 30
	s.segFirstMs, s.segBeatPos, s.beatPos = firstms, beatpos, beatpos
	nb4 := sdiv(nb-beatpos+1, 4)
	s.f.LP16, s.f.AllPow16, s.f.Pow16b, s.f.LowPeak = zf(4*nb), zf(4*nb), zf(4*nb), zf(nb)
	s.f.FFT1 = newMatrix(4*nb4, 1024)
	s.f.MidPeak, s.f.LowPeak2, s.f.HiHat = zf(nb), zf(nb), zu(nb)
	s.f.RPHP, s.f.LowLevel, s.f.RP2HP = zu(16*nb4), zf(nb), zu(16*nb4)
	s.f.LowPeak4, s.f.MidLevel, s.f.Band1, s.f.Band2 = zf(4*nb), zf(nb), zf(nb), zf(nb)
	s.f.FFT2 = newMatrix(2*nb4, 2048)
	s.f.LP16At40 = zf(4 * nb)
	cols := cvt(float64(fp.FMA(float64(s.total), 0.125, -fp.Frintz(float64(c.fs8*dbits(0x3FF391C8E4723919)))) * 0.00390625))
	s.f.IntroEnd = newMatrix(72, cols)
	s.f.AllLevel, s.f.HighPeak32 = zf(nb), zf(8*nb)
	s.lpk100, s.lpk5, s.ll150, s.ll5, s.lp100 = c.lpk100, c.lpk5, c.ll150, c.ll5, c.lp100_32
	s.lp40a, s.lp40b, s.lp40c, s.lp40d = c.lp40, c.lp40, c.lp40, c.lp40
	s.ml500, s.ml5 = c.ml500, c.ml5
	s.mpA, s.mpB, s.mpC, s.mpD, s.mp10 = c.mpA, c.mpB, c.mpC, c.mpD, c.mp10
	s.rp = rpHP{gmax: k1e4, lp: cloneLP(c.rpLP), lp10: c.rpLP10}
	s.rp2 = rp2HP{gmax: k1e4, hp: [4]cfilter{c.rp2HPa, c.rp2HPb, c.rp2HPa, c.rp2HPb}, lp: cloneLP(c.rpLP),
		lp10: c.rpLP10, lp10b: c.rpLP10}
	s.db500a, s.db500b, s.db5a, s.db5b = c.db500a, c.db500b, c.db5a, c.db5b
	s.hpA, s.hpB, s.hpC, s.hpD, s.hp10 = c.hpA, c.hpB, c.hpC, c.hpD, c.hp10
	return s
}

func putf(dst []float64, end int, src []float64) {
	if n := len(src); n > 0 {
		copy(dst[end-n:end], src)
	}
}

func putu(dst []uint8, end int, src []uint8) {
	if n := len(src); n > 0 {
		copy(dst[end-n:end], src)
	}
}

func putPat(dst, pat []uint8, dd8, b8c int) []uint8 {
	q := cvt(float64(float64(dd8-b8c+1) * 0.25))
	o := q*16 - len(pat)
	if o < 0 || q < 1 {
		return make([]uint8, 1)
	}
	copy(dst[o:o+len(pat)], pat)
	return dst
}

func putRows(dst matrix, base int, src matrix) {
	if src.Rows > 0 {
		copy(dst.Data[base*dst.Cols:(base+src.Rows)*dst.Cols], src.Data)
	}
}

func (s *stageC) step(blk []float64) bool {
	c := s.c
	nb := s.nb
	b90_0 := s.segBeatPos
	firstms := s.segFirstMs
	n := len(blk)
	r2, r8, r32 := s.hpf.resample(blk), s.rs8.resample(blk), s.rs32.resample(blk)
	s.buf2 = append(s.buf2, r2...)
	s.buf8 = append(s.buf8, r8...)
	s.buf32 = append(s.buf32, r32...)
	s.fed += n
	fm := float64(float64(firstms) * 0.001)
	b40 := s.beatSec
	s.segBars = cvt((dbits(0x40418E147AE147AE) - fp.FMA(b40, float64(s.segBeatPos-1), fm)) / float64(b40*4.0))
	cnt := (s.segBeatPos - 1) + s.segBars*4
	dt := float64(n) / c.fs
	s.n2 += len(r2)
	s.n8 += len(r8)
	s.n32 += len(r32)
	s.segTime = s.segTime + dt
	s.time = s.time + dt
	d14 := 0.0
	if s.segment == 1 {
		d14 = fm
	}
	k2, k8, k32 := 0, 0, 0
	var c2, c8, c32 []float64
	if s.segTime >= fp.FMA(b40, float64(cnt), fm) && nb >= s.done+cnt {
		s.state = 1
		e2, e8, e32 := s.beats2[cnt], s.beats8[cnt], s.beats32[cnt]
		if s.n2 >= e2 {
			k2 = e2 - 1
			c2 = append([]float64(nil), s.buf2[k2:s.n2]...)
			s.buf2 = s.buf2[:k2]
		} else {
			k2 = s.n2
		}
		if s.n8 >= e8 && len(s.buf8) >= e8 && len(s.buf8) >= s.n8 {
			k8 = e8 - 1
			c8 = append([]float64(nil), s.buf8[k8:s.n8]...)
			s.buf8 = s.buf8[:k8]
		} else {
			k8 = s.n8
		}
		if s.n32 >= e32 && len(s.buf32) >= e32 && len(s.buf32) >= s.n32 {
			k32 = e32 - 1
			c32 = append([]float64(nil), s.buf32[k32:s.n32]...)
			s.buf32 = s.buf32[:k32]
		} else {
			k32 = s.n32
		}
		t := fp.FMA(float64(s.segBars), -4.0, -float64(b90_0-1))
		s.segTime = s.segTime + fp.FMA(t, b40, -fm)
	}
	if s.fed >= s.total {
		if s.state == 0 {
			k2, k8, k32 = s.n2, s.n8, s.n32
			s.buf2, s.buf8, s.buf32 = s.buf2[:k2], s.buf8[:k8], s.buf32[:k32]
			cnt = cvt((s.segTime - d14) / b40)
			s.segTime = fp.FMA(float64(b40*-4.0), float64(s.segBars), s.time-float64(firstms))
		}
		s.state = 2
	}
	if s.state < 1 || cnt < 1 || nb <= s.done {
		return s.state == 2
	}
	if s.nonzero == 0 {
		for _, v := range s.buf32 {
			if v != 0 {
				s.nonzero = 1
				break
			}
		}
	}
	if nb < s.done+cnt {
		cnt = nb - s.done
		s.done = nb
	} else {
		s.done += cnt
	}
	dd8 := s.done
	bpm, fs2, fs8, fs32 := s.bpm, c.fs2, c.fs8, c.fs32

	lp, lp4, fl := lowPeak(&s.lpk100, &s.lpk5, s.buf32, s.beats32, cnt, bpm, fs32, s.prevLowPeak)
	putf(s.f.LowPeak, dd8, lp)
	putf(s.f.LowPeak4, 4*dd8, lp4)
	putf(s.f.LowPeak2, dd8, fl)
	s.prevLowPeak = s.f.LowPeak[dd8-1]
	putf(s.f.LowLevel, dd8, lowLevel(&s.ll150, &s.ll5, s.buf32, s.beats32, cnt, bpm, fs32))
	q4, _ := lowPower16(&s.lp100, s.buf32, bpm, fs32, s.beats32, cnt)
	putf(s.f.LP16, 4*dd8, q4)
	putf(s.f.LP16At40, 4*dd8, lowPower16At40(s, s.buf32, s.beats32, cnt, bpm, fs32))
	putf(s.f.MidLevel, dd8, midLevel(&s.ml500, &s.ml5, s.buf8, s.beats8, cnt, bpm, fs8))
	putf(s.f.MidPeak, dd8, midPeak(s, s.buf8, s.beats8, cnt, bpm, fs8))
	putf(s.f.AllLevel, dd8, allLevel(s.buf8, s.beats8, cnt, bpm, fs8))
	p16, m16 := allPower16(s.buf8, s.beats8, cnt, bpm, fs8)
	putf(s.f.AllPow16, 4*dd8, p16)
	putf(s.f.Pow16b, 4*dd8, m16)
	s.f.RPHP = putPat(s.f.RPHP, rhythmHP(&s.rp, s.buf8, firstms, s.segBeatPos, s.segment, s.beats8, cnt, bpm, fs8), dd8, s.beatPos)
	s.f.RP2HP = putPat(s.f.RP2HP, rhythm2HP(&s.rp2, s.buf8, firstms, s.segBeatPos, s.segment, s.beats8, cnt, bpm, fs8), dd8, s.beatPos)
	putu(s.f.HiHat, dd8, hiHat(s.buf2, s.beats2, cnt, bpm, fs2))
	fr, nfr, first := introEndFindA(&c.ie, &s.ie, s.buf8, 0, b90_0, s.state, bpm, fs8)
	if s.segment == 1 {
		s.introFirst = first
	}
	s.introCols += nfr
	if nfr > 0 {
		for r := 0; r < 72; r++ {
			copy(s.f.IntroEnd.Row(r)[s.introCols-nfr:s.introCols], fr[r])
		}
	}
	f2 := fftCalc(&c.fft[1], s.buf8, b90_0, s.beats8, cnt, bpm, fs8, 2)
	putRows(s.f.FFT2, cvt(float64(float64(dd8-s.beatPos+1)*0.25))*2-f2.Rows, f2)
	f1 := fftCalc(&c.fft[0], s.buf8, b90_0, s.beats8, cnt, bpm, fs8, 4)
	putRows(s.f.FFT1, sdiv(dd8-s.beatPos+1, 4)*4-f1.Rows, f1)
	o1, o2 := divBand(s, s.buf32, s.buf8, s.beats32, s.beats8, cnt)
	putf(s.f.Band1, dd8, o1)
	putf(s.f.Band2, dd8, o2)
	putf(s.f.HighPeak32, 8*dd8, highPeak32(s, s.buf2, s.beats2, cnt, fs2, bpm))
	if s.state == 2 {
		return true
	}
	if s.state != 1 {
		return false
	}
	if s.n2 > k2 {
		s.buf2 = c2
	} else {
		s.buf2 = nil
	}
	if s.n8 > k8 {
		s.buf8 = c8
	} else {
		s.buf8 = nil
	}
	if s.n32 > k32 {
		s.buf32 = c32
	} else {
		s.buf32 = nil
	}
	s.n2 -= k2
	s.n8 -= k8
	s.n32 -= k32
	s.state, s.segFirstMs, s.segBeatPos = 0, 0, 1
	m := nb + 1
	for _, a := range [3][]int{s.beats2, s.beats8, s.beats32} {
		if nb >= 0 {
			v := a[cnt]
			for i := 0; i < m; i++ {
				a[i] -= v
			}
		}
		if m-cnt >= 1 {
			for i := 0; i < m-cnt; i++ {
				a[i] = a[i+cnt] + 1
			}
		}
	}
	s.segment++
	return false
}

func (s *stageC) run(mono []float64, block int) error {
	mono = mono[:s.total]
	for pos := 0; ; {
		end := min(pos+block, len(mono))
		blk := mono[pos:end]
		pos = end
		if s.step(blk) {
			break
		}
		if len(blk) == 0 {
			return errShortPCM
		}
	}
	s.f.Beats8, s.f.NumBeats, s.f.IntroCols, s.f.IntroFirst, s.f.IntroFlag = s.beats8, s.nb, s.introCols, s.introFirst, s.nonzero
	return nil
}
