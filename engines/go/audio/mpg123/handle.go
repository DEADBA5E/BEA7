// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Port of the parts of mpg123 1.15.3 libmpg123.c / frame.c / format.c / optimize.c that
// ! rekordbox's feed-mode usage reaches, copyright the mpg123 project (Michael Hipp,
// ! Thomas Orgis); see LICENSE.

package mpg123

import "github.com/DEADBA5E/DEADBEA7/engines/go/audio/mp3"

const (
	Done      = -12
	Err       = -1
	NeedMore  = -10
	NewFormat = -11
	OK        = 0
)

const (
	bsSlack           = 4096 // ! bytes after bsspace[1]: other handle fields in C, zeros here
	bsSpace           = maxFrameSize + 512
	frameAccurate     = 0x1
	frameFrankenstein = 0x2
	maxFrameSize      = 3456

	mdDual  = 2
	mdJoint = 1
	mdMono  = 3

	mdStereo   = 0
	sblimit    = 32
	singleLeft = 0
	singleMix  = 3

	singleStereo = -1
	sslimit      = 18
)

type Handle struct {
	afCh, afRate int

	afValid  bool
	bc       bufferchain
	bitindex int

	bitrateIndex, errorProtection        int
	bitreservoir                         uint32
	bo                                   int
	bsbuf, bsbufold                      int
	bsnum                                int
	bsspace                              [2*bsSpace + bsSlack]byte
	decoderChange, fresh                 bool
	err                                  int
	filelen                              int64
	filepos                              int64
	fill                                 int
	firstframe, ignoreframe              int64
	firsthead, oldhead                   uint32
	framesize, freeformat, ssize, stereo int
	freeformatFramesize                  int

	fsizeold     int
	headerChange int
	hybridBlc    [2]int
	hybridBlock  [2][2][sblimit * sslimit]float32
	l1fraction   [2][sblimit]float32
	l2fraction   [2][4][sblimit]float32
	// ! layerscratch: hybrid_in[2][SBLIMIT][SSLIMIT] followed by hybrid_out[2][SSLIMIT][SBLIMIT],
	// ! as in C, so that dequantisation overruns of hybrid_in land in hybrid_out (+ slack).
	l3scratch               [4*sblimit*sslimit + 1024]float32
	lay, lsf, mpeg25, sfreq int

	mode, modeExt, padding int
	newFormat              bool
	num, playnum           int64
	out                    []int16

	realBuffs      [2][2][0x110]float32
	reqCh, reqRate int
	scalefacs      [2*39 + 16]int
	silentResync   int

	single     int
	stateFlags int

	toDecode, toIgnore bool
	trackFrames        int64

	vbr         int
	wordpointer int
}

func Open(rate, channels int) mp3.Decoder { return New(rate, channels) }

func New(rate, channels int) *Handle {
	h := &Handle{reqCh: channels, reqRate: rate}
	h.decoderChange = true
	h.bc.init()
	h.frameFixedReset()
	h.out = make([]int16, 1152*2)
	h.OpenFeed()
	return h
}

func (h *Handle) OpenFeed() {

	if h.bc.blocks != nil || h.bc.pool != nil {
		h.bc.reset()
	}
	if h.newFormat {
		h.afValid = false
		h.newFormat = false
	}
	h.frameReset()

	h.bc.init()
	h.bc.fillPool()
	h.filelen = 0
	h.filepos = 0
}

func (h *Handle) Feed(b []byte) {
	if len(b) > 0 {
		h.bc.add(b)
		if h.err == errReader {
			h.err = OK
		}
	}
}

const (
	errBadOutFmt   = 1
	errOutOfSync   = 22
	errReader      = 37
	errResyncFail  = 23
	vbrABR         = 2
	vbrCBR, vbrVBR = 0, 1
)

func (h *Handle) frameReset() {
	h.frameBuffersReset()
	h.frameFixedReset()
}

func (h *Handle) frameBuffersReset() {
	h.fill = 0
	h.bsnum = 0
	h.bsbuf = 1 * bsSpace
	h.bsbufold = h.bsbuf
	h.bitreservoir = 0
	h.realBuffs = [2][2][0x110]float32{}
	clear(h.bsspace[:2*bsSpace])
	h.hybridBlc = [2]int{}
	h.hybridBlock = [2][2][sblimit * sslimit]float32{}
}

func (h *Handle) frameFixedReset() {
	h.toDecode, h.toIgnore = false, false
	h.num = -1
	h.playnum = -1
	h.stateFlags = frameAccurate
	h.silentResync = 0
	h.oldhead, h.firsthead = 0, 0
	h.vbr = vbrCBR
	h.trackFrames = 0
	h.framesize = 0
	h.fsizeold = 0
	h.firstframe = 0
	h.ignoreframe = h.firstframe - 4
	h.fresh = true
	h.newFormat = false
	h.bo = 1
	h.errorProtection = 0
	h.freeformatFramesize = -1
}

func (h *Handle) spf() int {
	switch {
	case h.lay == 1:
		return 384
	case h.lay == 2:
		return 1152
	case h.lsf != 0 || h.mpeg25 != 0:
		return 576
	}
	return 1152
}

func (h *Handle) frameFreq() int { return freqs[h.sfreq] }

func (h *Handle) frameOutputFormat() int {
	ch := h.stereo
	fit := func(c int) bool { return c == h.reqCh && h.frameFreq() == h.reqRate }
	switch {
	case fit(ch):
	case ch == 2 && fit(1):
		ch = 1
	case ch == 1 && fit(2):
		ch = 2
	default:
		h.err = errBadOutFmt
		return -1
	}
	if h.afValid && h.afRate == h.reqRate && h.afCh == ch {
		return 0
	}
	h.afValid, h.afRate, h.afCh = true, h.reqRate, ch
	return 1
}

func (h *Handle) decodeUpdate() int {
	if h.num < 0 {
		h.err = 5
		return Err
	}
	b := h.frameOutputFormat()
	if b < 0 {
		return Err
	}
	if b == 1 {
		h.newFormat = true
	}

	if h.afCh == 1 {
		h.single = singleMix
	} else {
		h.single = singleStereo
	}

	h.realBuffs = [2][2][0x110]float32{}
	if need := 1152 * h.afCh; len(h.out) < need {
		h.out = make([]int16, need)
	}
	h.fill = 0
	return 0
}

func (h *Handle) getNextFrame() int {
	change := h.decoderChange
	for {
		if h.toIgnore && h.num < h.firstframe && h.num >= h.ignoreframe {
			h.doLayer()
			h.fill = 0
			h.toIgnore, h.toDecode = false, false
		}
		h.toDecode = false
		b := h.readFrame()
		if b == NeedMore {
			return NeedMore
		} else if b <= 0 {
			if b == 0 || (h.filelen >= 0 && h.filepos == h.filelen) {
				h.trackFrames = h.num + 1
				return Done
			}
			return Err
		}
		if h.headerChange > 1 {
			change = true
		}
		h.playnum++
		if h.num < h.firstframe {
			if !(h.toIgnore && h.num < h.firstframe && h.num >= h.ignoreframe) {
				h.frameSkip()
			}
		} else {
			break
		}
	}
	if change {
		if h.decodeUpdate() < 0 {
			return Err
		}
		h.decoderChange = false
		if h.fresh {

			h.firstframe = h.num
			pre := int64(4)
			if h.lay != 3 && pre > 2 {
				pre = 2
			}
			h.ignoreframe = h.firstframe - pre
			h.fresh = false
		}
	}
	return OK
}

func (h *Handle) frameSkip() {
	if h.lay == 3 {
		h.setPointer(512)
	}
}

func (h *Handle) DecodeFrame() (int, []int16) {
	h.fill = 0
	for {
		if h.toDecode {
			if h.newFormat {
				h.newFormat = false
				return NewFormat, nil
			}
			h.decodeTheFrame()
			h.toDecode, h.toIgnore = false, false
			return OK, h.out[:h.fill]
		}
		if b := h.getNextFrame(); b < 0 {
			return b, nil
		}
	}
}

func (h *Handle) decodeTheFrame() {
	needed := h.spf() * h.afCh
	h.doLayer()
	if h.fill < needed {
		clear(h.out[h.fill:needed])
		h.fill = needed
	}
}

func (h *Handle) doLayer() {
	switch h.lay {
	case 3:
		h.doLayer3()
	case 2:
		h.doLayer2()
	case 1:
		h.doLayer1()
	}
}
