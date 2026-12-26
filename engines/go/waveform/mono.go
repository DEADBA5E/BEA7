package waveform

import (
	"math"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/fp"
)

// ! CBeatAnalyzeLib's table (0x103771ce0), shared with LoudViewMaker+0x3388: V_Devide @10015a338 returns
// ! 25 for h >= vDevide[0] down to 3 for h >= vDevide[22], else 2.
var vDevide = [23]uint32{
	0x47466666, 0x4719999a, 0x46f0a3d7, 0x46ca3d71, 0x46b5c28f, 0x46a66666, 0x46970a3d, 0x4687ae14,
	0x467851ec, 0x4668f5c3, 0x4659999a, 0x464a3d71, 0x463ae148, 0x462b851f, 0x461c28f6, 0x460ccccd,
	0x45fae148, 0x45dc28f6, 0x45bd70a4, 0x459eb852, 0x45800000, 0x45428f5c, 0x4509374c,
}

var dotsSteps = [13]int64{0x50c2, 0x4025, 0x32f4, 0x2879, 0x2025, 0x1989, 0x1448, 0x101c, 0xccb, 0xa29, 0x812, 0x669, 0x517}

func vDivide(h float32) uint8 {
	x := fp.Fmaxnm32(h, 0)
	if !(h > 0) && x == 0 {
		return 2
	}
	for i, t := range vDevide {
		if x >= math.Float32frombits(t) {
			return uint8(25 - i)
		}
	}
	return 2
}

func dotsLevel(h float32) uint8 {
	x := fp.Fcvtzs64(float64(h))
	if x == 0 {
		return 1
	}
	for i, t := range dotsSteps {
		if x > t {
			return uint8(15 - i)
		}
	}
	return 2
}

// ! The legacy BeatAnalyzer_2_0 Analyzer's LoudViewMaker and ZoomViewMaker as Analyzer::setSample
// ! @1011700ac feeds them (blocks of sr/75 frames, the last one partial), converted to tag bodies by
// ! CBeatAnalyzeThread::notifyLoud, notifyDots and notifyZoom.
func mono(in Input) (preview, tiny, detail []byte, err error) {
	if _, ok := zoomTan[in.SR]; !ok {
		return nil, nil, nil, errors.Newf("waveform: unsupported sample rate %d: the legacy analyzer runs at 44100 or 48000 Hz", in.SR)
	}
	l, r := in.L, in.R
	if in.Channels == 1 || r == nil {
		r = l
	}
	if len(r) != len(l) {
		return nil, nil, nil, errors.Newf("waveform: channel lengths differ (%d, %d)", len(l), len(r))
	}
	total := len(l)
	l16, r16 := samples.get(total), samples.get(total)
	defer samples.put(l16)
	defer samples.put(r16)
	for i := range total {
		l16[i], r16[i] = int16(fp.Fcvtzs32(float64(l[i]))), int16(fp.Fcvtzs32(float64(r[i])))
	}
	z := newZoomMaker(in.SR, total)
	zoomDone := make(chan []byte, 1)
	go func() { zoomDone <- z.run(l16, r16) }()

	lm := newLoudMaker(in.SR, total)
	filters := monoFilters(in.SR)
	blk := int(lm.blk)
	chunk := 128 * blk
	mb := make([]float32, chunk)
	var bands [3][]float32
	var res [3][]blockResult
	for g := range bands {
		bands[g], res[g] = make([]float32, chunk), make([]blockResult, chunk/blk)
	}
	var wg sync.WaitGroup
	for p := 0; p < total; p += chunk {
		n := min(chunk, total-p)
		nb := (n + blk - 1) / blk
		for i := range n {
			mb[i] = float32((r[p+i] + l[p+i]) * 0x1p-16)
		}
		for g := range bands {
			wg.Go(func() {
				x := bands[g][:n]
				filters[g](mb[:n], x)
				for i := range x {
					x[i] *= 32768
				}
				lm.detect(g, x, res[g][:nb])
			})
		}
		wg.Wait()
		for i := range n {
			mb[i] *= 32768
		}
		for k := range nb {
			lm.account(mb[k*blk:min((k+1)*blk, n)], &res[0][k], &res[1][k], &res[2][k])
		}
	}

	preview = make([]byte, loudN)
	for i := range preview {
		preview[i] = 2
		if int64(i) < lm.loudDone {
			preview[i] = vDivide(lm.loudH[i]) | lm.loudDB[i].color()<<5
		}
	}
	tiny = make([]byte, dotsN)
	for i := range tiny {
		tiny[i] = 1
		if int64(i) < lm.dotsDone {
			tiny[i] = dotsLevel(lm.dotsH[i])
		}
	}
	return preview, tiny, <-zoomDone, nil
}
