// ! SPDX-License-Identifier: Apache-2.0
// ! Port of Apple's ALAC reference decoder (ALACDecoder.cpp, matrix_dec.c), copyright 2011 Apple
// ! Inc.; see LICENSE. Modified: translated to Go, samples come out as right-justified int32 at
// ! the stream's bit depth, not packed 16/24/32-bit, and corrupt packets return errors
// ! rather than overrun buffers.

package alac

import (
	"encoding/binary"

	"github.com/cockroachdb/errors"
)

var (
	ErrConfig  = errors.New("alac: bad magic cookie")
	ErrCorrupt = errors.New("alac: corrupt packet")
)

type Config struct {
	AvgBitRate        uint32
	BitDepth          uint8
	CompatibleVersion uint8
	FrameLength       uint32
	KB, MB, PB        uint8
	MaxFrameBytes     uint32
	MaxRun            uint16
	NumChannels       uint8
	SampleRate        uint32
}

// ! ALACDecoder::Init: older encoders wrap the config in 'frma' and 'alac' atoms.
func ParseConfig(cookie []byte) (Config, error) {
	if len(cookie) >= 8 && string(cookie[4:8]) == "frma" {
		cookie = cookie[min(12, len(cookie)):]
	}
	if len(cookie) >= 8 && string(cookie[4:8]) == "alac" {
		cookie = cookie[min(12, len(cookie)):]
	}
	if len(cookie) < 24 {
		return Config{}, ErrConfig
	}
	c := Config{
		AvgBitRate:        binary.BigEndian.Uint32(cookie[16:]),
		BitDepth:          cookie[5],
		CompatibleVersion: cookie[4],
		FrameLength:       binary.BigEndian.Uint32(cookie),
		KB:                cookie[8],
		MB:                cookie[7],
		MaxFrameBytes:     binary.BigEndian.Uint32(cookie[12:]),
		MaxRun:            binary.BigEndian.Uint16(cookie[10:]),
		NumChannels:       cookie[9],
		PB:                cookie[6],
		SampleRate:        binary.BigEndian.Uint32(cookie[20:]),
	}
	switch {
	case c.CompatibleVersion != 0:
		return c, errors.Wrapf(ErrConfig, "version %d", c.CompatibleVersion)
	case c.BitDepth != 16 && c.BitDepth != 20 && c.BitDepth != 24 && c.BitDepth != 32:
		return c, errors.Wrapf(ErrConfig, "%d-bit", c.BitDepth)
	case c.NumChannels < 1 || c.NumChannels > 8:
		return c, errors.Wrapf(ErrConfig, "%d channels", c.NumChannels)
	case c.FrameLength < 1 || c.FrameLength > 1<<16:
		return c, errors.Wrapf(ErrConfig, "frame length %d", c.FrameLength)
	}
	return c, nil
}

type Decoder struct {
	buf              []byte
	cfg              Config
	mixU, mixV, pred []int32
}

func NewDecoder(c Config) *Decoder {
	n := max(int(c.FrameLength), 32)
	return &Decoder{cfg: c, mixU: make([]int32, n), mixV: make([]int32, n), pred: make([]int32, n)}
}

func (d *Decoder) Config() Config { return d.cfg }

// ! mShiftBuffer is a uint16 view of mPredictor (little-endian halves), and 32-bit matrixed
// ! stereo reads it even when nothing was shifted.
func (d *Decoder) setShift(i int, v uint32) {
	p := &d.pred[i>>1]
	if i&1 == 0 {
		*p = int32(uint32(*p)&0xffff0000 | v&0xffff)
	} else {
		*p = int32(uint32(*p)&0xffff | v<<16)
	}
}

func (d *Decoder) shift(i int) int32 { return int32(uint32(d.pred[i>>1]) >> (16 * (i & 1)) & 0xffff) }

const (
	idSCE = iota
	idCPE
	idCCE
	idLFE
	idDSE
	idPCE
	idFIL
	idEND
)

// ! Decode writes up to FrameLength frames of NumChannels interleaved samples to out, each
// ! sign-extended from the stream's bit depth, and returns the frame count. Elements appear in
// ! bitstream order (ALAC channel order); missing channels are zero.
func (d *Decoder) Decode(packet []byte, out []int32) (int, error) {
	c := &d.cfg
	nch := int(c.NumChannels)
	if len(out) < int(c.FrameLength)*nch {
		return 0, errors.Newf("alac: output buffer of %d samples, need %d", len(out), int(c.FrameLength)*nch)
	}
	if need := len(packet) + padding; cap(d.buf) < need {
		d.buf = make([]byte, need)
	}
	d.buf = d.buf[:len(packet)+padding]
	copy(d.buf, packet)
	clear(d.buf[len(packet):])
	b := &bitBuffer{b: d.buf, end: len(packet)}
	numSamples := int(c.FrameLength)
	outSamples := numSamples
	ch := 0
	bd := uint32(c.BitDepth)
	ext := 32 - bd
	var coefsU, coefsV [32]int16
	for ch < nch {
		if b.cur >= b.end {
			return 0, ErrCorrupt
		}
		pb := uint32(c.PB)
		tag := b.readSmall(3)
		switch tag {
		case idSCE, idLFE:
			b.readSmall(4)
			if b.read(12) != 0 {
				return 0, ErrCorrupt
			}
			hdr := b.read(4)
			partial := hdr >> 3
			shifted := hdr >> 1 & 3
			if shifted == 3 {
				return 0, ErrCorrupt
			}
			escape := hdr & 1
			chanBits := bd - shifted*8
			if partial != 0 {
				numSamples = int(b.read(16)<<16 | b.read(16))
				if numSamples > int(c.FrameLength) {
					return 0, ErrCorrupt
				}
			}
			var shiftBits bitBuffer
			if escape == 0 {
				b.read(8)
				b.read(8)
				h := b.read(8)
				modeU, denShiftU := h>>4, h&0xf
				h = b.read(8)
				pbFactorU, numU := h>>5, int(h&0x1f)
				for i := range numU {
					coefsU[i] = int16(b.read(16))
				}
				if shifted != 0 {
					shiftBits = *b
					b.advance(shifted * 8 * uint32(numSamples))
				}
				if b.cur > b.end {
					return 0, ErrCorrupt
				}
				p := newAGParams(uint32(c.MB), pb*pbFactorU/4, uint32(c.KB))
				if err := dynDecomp(p, b, d.pred, numSamples, chanBits); err != nil {
					return 0, err
				}
				if modeU != 0 {
					unpcBlock(d.pred, d.pred, numSamples, nil, 31, chanBits, 0)
				}
				unpcBlock(d.pred, d.mixU, numSamples, coefsU[:], numU, chanBits, denShiftU)
			} else {
				if b.left() < int(chanBits)*numSamples {
					return 0, ErrCorrupt
				}
				readEscape(b, d.mixU[:numSamples], nil, chanBits)
				shifted = 0
			}
			if shifted != 0 {
				for i := range numSamples {
					d.setShift(i, shiftBits.read(shifted*8))
				}
			}
			sh := shifted * 8
			for i, j := 0, ch; i < numSamples; i, j = i+1, j+nch {
				v := d.mixU[i]
				if shifted != 0 && bd >= 24 {
					v = v<<sh | d.shift(i)
				}
				out[j] = v << ext >> ext
			}
			ch++
			outSamples = numSamples
		case idCPE:
			if ch+2 > nch {
				return d.zero(out, ch, outSamples), nil
			}
			b.readSmall(4)
			if b.read(12) != 0 {
				return 0, ErrCorrupt
			}
			hdr := b.read(4)
			partial := hdr >> 3
			shifted := hdr >> 1 & 3
			if shifted == 3 {
				return 0, ErrCorrupt
			}
			escape := hdr & 1
			chanBits := bd - shifted*8 + 1
			if partial != 0 {
				numSamples = int(b.read(16)<<16 | b.read(16))
				if numSamples > int(c.FrameLength) {
					return 0, ErrCorrupt
				}
			}
			var mixBits uint32
			var mixRes int32
			var shiftBits bitBuffer
			if escape == 0 {
				mixBits = b.read(8)
				mixRes = int32(int8(b.read(8)))
				h := b.read(8)
				modeU, denShiftU := h>>4, h&0xf
				h = b.read(8)
				pbFactorU, numU := h>>5, int(h&0x1f)
				for i := range numU {
					coefsU[i] = int16(b.read(16))
				}
				h = b.read(8)
				modeV, denShiftV := h>>4, h&0xf
				h = b.read(8)
				pbFactorV, numV := h>>5, int(h&0x1f)
				for i := range numV {
					coefsV[i] = int16(b.read(16))
				}
				if shifted != 0 {
					shiftBits = *b
					b.advance(shifted * 8 * 2 * uint32(numSamples))
				}
				if b.cur > b.end {
					return 0, ErrCorrupt
				}
				p := newAGParams(uint32(c.MB), pb*pbFactorU/4, uint32(c.KB))
				if err := dynDecomp(p, b, d.pred, numSamples, chanBits); err != nil {
					return 0, err
				}
				if modeU != 0 {
					unpcBlock(d.pred, d.pred, numSamples, nil, 31, chanBits, 0)
				}
				unpcBlock(d.pred, d.mixU, numSamples, coefsU[:], numU, chanBits, denShiftU)
				p = newAGParams(uint32(c.MB), pb*pbFactorV/4, uint32(c.KB))
				if err := dynDecomp(p, b, d.pred, numSamples, chanBits); err != nil {
					return 0, err
				}
				if modeV != 0 {
					unpcBlock(d.pred, d.pred, numSamples, nil, 31, chanBits, 0)
				}
				unpcBlock(d.pred, d.mixV, numSamples, coefsV[:], numV, chanBits, denShiftV)
			} else {
				chanBits = bd
				if b.left() < 2*int(chanBits)*numSamples {
					return 0, ErrCorrupt
				}
				readEscape(b, d.mixU[:numSamples], d.mixV[:numSamples], chanBits)
				shifted = 0
			}
			if shifted != 0 {
				for i := 0; i < 2*numSamples; i += 2 {
					d.setShift(i, shiftBits.read(shifted*8))
					d.setShift(i+1, shiftBits.read(shifted*8))
				}
			}
			d.unmix(out[ch:], numSamples, mixBits, mixRes, shifted)
			ch += 2
			outSamples = numSamples
		case idCCE, idPCE:
			return 0, errors.Wrapf(ErrCorrupt, "unsupported element %d", tag)
		case idDSE:
			b.readSmall(4)
			align := b.readOne()
			n := b.readSmall(8)
			if n == 255 {
				n += b.readSmall(8)
			}
			if align != 0 {
				b.byteAlign()
			}
			b.advance(n * 8)
			if b.cur > b.end {
				return 0, ErrCorrupt
			}
		case idFIL:
			n := b.readSmall(4)
			if n == 15 {
				n += b.readSmall(8) - 1
			}
			b.advance(n * 8)
			if b.cur > b.end {
				return 0, ErrCorrupt
			}
		case idEND:
			return d.zero(out, ch, outSamples), nil
		}
	}
	return outSamples, nil
}

func readEscape(b *bitBuffer, u, v []int32, chanBits uint32) {
	shift := 32 - chanBits
	get := func() int32 {
		if chanBits <= 16 {
			return int32(b.read(chanBits)) << shift >> shift
		}
		x := int32(b.read(16)) << 16 >> shift
		return x | int32(b.read(chanBits-16))
	}
	for i := range u {
		u[i] = get()
		if v != nil {
			v[i] = get()
		}
	}
}

func (d *Decoder) unmix(out []int32, n int, mixBits uint32, mixRes int32, shifted uint32) {
	nch := int(d.cfg.NumChannels)
	bd := uint32(d.cfg.BitDepth)
	ext := 32 - bd
	sh := shifted * 8
	mixBits &= 31
	u, v := d.mixU[:n], d.mixV[:n]
	orShift := bd >= 24 && shifted != 0 || bd == 32 && mixRes != 0
	for i, j := 0, 0; i < n; i, j = i+1, j+nch {
		l, r := u[i], v[i]
		if mixRes != 0 {
			l = u[i] + v[i] - mixRes*v[i]>>mixBits
			r = l - v[i]
		}
		if orShift {
			l = l<<sh | d.shift(2*i)
			r = r<<sh | d.shift(2*i+1)
		}
		out[j] = l << ext >> ext
		out[j+1] = r << ext >> ext
	}
}

func (d *Decoder) zero(out []int32, ch, n int) int {
	nch := int(d.cfg.NumChannels)
	for ; ch < nch; ch++ {
		for j := ch; j < n*nch; j += nch {
			out[j] = 0
		}
	}
	return n
}
