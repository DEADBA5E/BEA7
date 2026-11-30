// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Port of mpg123 1.15.3 synth.h / synth.c / synth_mono.h for 16-bit 1:1 output, generic
// ! decoder, copyright the mpg123 project (Michael Hipp, Thomas Orgis); see LICENSE.
// ! The sums use the fused-multiply-add chains of rekordbox's bundled arm64 build
// ! (doc/spec/08-mpg123.md §3).

package mpg123

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

// ! writeSample is WRITE_SHORT_SAMPLE without ACCURATE_ROUNDING: clip, else truncate (fcvtzs).
func writeSample(sum float32) int16 {
	switch {
	case sum > 32767.0:
		return 0x7fff
	case sum < -32768.0:
		return -0x8000
	}
	return int16(fp.Fcvtzs32(float64(sum)))
}

func (h *Handle) synth1to1(bandPtr []float32, channel int, out []int16) {
	var buf *[2][0x110]float32
	if channel == 0 {
		h.bo--
		h.bo &= 0xf
		buf = &h.realBuffs[0]
	} else {
		buf = &h.realBuffs[1]
	}
	var b0 []float32
	var bo1 int
	if h.bo&1 != 0 {
		b0 = buf[0][:]
		bo1 = h.bo
		dct64(buf[1][(h.bo+1)&0xf:], buf[0][h.bo:], bandPtr)
	} else {
		b0 = buf[1][:]
		bo1 = h.bo + 1
		dct64(buf[0][h.bo:], buf[1][h.bo+1:], bandPtr)
	}

	window := decwin[:]
	w := 16 - bo1
	bi := 0
	o := 0
	for j := 16; j > 0; j-- {
		out[o] = writeSample(sumEvenOdd((*[16]float32)(window[w:w+16]), (*[16]float32)(b0[bi:bi+16])))
		o += 2
		w += 32
		bi += 16
	}
	out[o] = writeSample(sumEven((*[16]float32)(window[w:w+16]), (*[16]float32)(b0[bi:bi+16])))
	o += 2
	bi -= 16
	w -= 32
	w += bo1 << 1
	for j := 15; j > 0; j-- {
		out[o] = writeSample(-sumReverse((*[16]float32)(window[w-16:w]), (*[16]float32)(b0[bi:bi+16])))
		o += 2
		w -= 32
		bi -= 16
	}
}

func (h *Handle) synthStereo(l, r []float32) {
	out := h.out[h.fill : h.fill+64]
	h.synth1to1(l, 0, out)
	h.synth1to1(r, 1, out[1:])
	h.fill += 64
}

func (h *Handle) synthMono(band []float32) {
	if h.afCh == 2 {
		out := h.out[h.fill : h.fill+64]
		h.synth1to1(band, 0, out)
		for i := 0; i < 64; i += 2 {
			out[i+1] = out[i]
		}
		h.fill += 64
		return
	}
	var tmp [64]int16
	h.synth1to1(band, 0, tmp[:])
	out := h.out[h.fill : h.fill+32]
	for i := range out {
		out[i] = tmp[2*i]
	}
	h.fill += 32
}
