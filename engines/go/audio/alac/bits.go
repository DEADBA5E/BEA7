// ! SPDX-License-Identifier: Apache-2.0
// ! Port of Apple's ALAC reference decoder (ALACBitUtilities.c), copyright 2011 Apple Inc.; see
// ! LICENSE. Modified: translated to Go, reads past the packet land in zero padding.

package alac

// ! Covers the widest element header (two 31-tap predictors) read before any bounds check.
const padding = 256

type bitBuffer struct {
	b   []byte
	bit uint32
	cur int
	end int
}

func (b *bitBuffer) read(n uint32) uint32 {
	v := uint32(b.b[b.cur])<<16 | uint32(b.b[b.cur+1])<<8 | uint32(b.b[b.cur+2])
	v = v << b.bit & 0xffffff
	b.bit += n
	v >>= 24 - n
	b.cur += int(b.bit >> 3)
	b.bit &= 7
	return v
}

func (b *bitBuffer) readSmall(n uint32) uint32 {
	v := (uint32(b.b[b.cur])<<8 | uint32(b.b[b.cur+1])) << b.bit & 0xffff
	b.bit += n
	v >>= 16 - n
	b.cur += int(b.bit >> 3)
	b.bit &= 7
	return v
}

func (b *bitBuffer) readOne() uint32 {
	v := uint32(b.b[b.cur]>>(7-b.bit)) & 1
	b.bit++
	b.cur += int(b.bit >> 3)
	b.bit &= 7
	return v
}

func (b *bitBuffer) advance(n uint32) {
	if n == 0 {
		return
	}
	pos := uint64(b.bit) + uint64(n)
	b.cur += int(pos >> 3)
	b.bit = uint32(pos & 7)
}

func (b *bitBuffer) byteAlign() {
	if b.bit != 0 {
		b.advance(8 - b.bit)
	}
}

func (b *bitBuffer) left() int { return (b.end-b.cur)*8 - int(b.bit) }

func read32(b []byte, at uint32) uint32 {
	_ = b[at+3]
	return uint32(b[at])<<24 | uint32(b[at+1])<<16 | uint32(b[at+2])<<8 | uint32(b[at+3])
}
