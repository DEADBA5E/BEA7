// ! SPDX-License-Identifier: Apache-2.0
// ! Port of Apple's ALAC reference decoder (ag_dec.c, adaptive Golomb-Rice decoding), copyright
// ! 2011 Apple Inc.; see LICENSE. Modified: translated to Go, the end-of-data check uses the
// ! packet's real length.

package alac

import "math/bits"

const (
	bitOff       = 24
	maxDatatype  = 16
	maxPrefix16  = 9
	maxPrefix32  = 9
	mdenShift    = qbShift - mmulShift - 1
	mmulShift    = 2
	moff         = 1 << (mdenShift - 2)
	nMaxMean     = 0xffff
	nMeanClamped = 0xffff
	qb           = 1 << qbShift
	qbShift      = 9
)

type agParams struct {
	kb, mb0, pb, wb uint32
}

func newAGParams(m, p, k uint32) agParams {
	return agParams{kb: k, mb0: m, pb: p, wb: 1<<(k&31) - 1}
}

func lead(m uint32) uint32 { return uint32(bits.LeadingZeros32(m)) }

func lg3a(x uint32) uint32 { return 31 - lead(x+3) }

func streamBits(in []byte, off, n uint32) uint32 {
	at := off / 8
	load1 := read32(in, at)
	var r uint32
	if n+off&7 > 32 {
		r = load1 << (off & 7)
		load2 := uint32(in[at+4])
		load2 >>= 8 - (n + off&7 - 32)
		r >>= 32 - n
		r |= load2
	} else {
		r = load1 >> (32 - n - off&7)
	}
	if n != 32 {
		r &^= 0xffffffff << n
	}
	return r
}

func dynGet(in []byte, pos *uint32, m, k uint32) uint32 {
	t := *pos
	s := read32(in, t>>3) << (t & 7)
	pre := lead(^s)
	var r uint32
	if pre >= maxPrefix16 {
		pre = maxPrefix16
		t += pre
		s <<= pre
		r = s >> (32 - maxDatatype)
		t += maxDatatype
	} else {
		t += pre + 1
		s <<= pre + 1
		v := s >> (32 - k)
		t += k
		r = pre*m + v - 1
		if v < 2 {
			r -= v - 1
			t--
		}
	}
	*pos = t
	return r
}

func dynGet32(in []byte, pos *uint32, m, k, maxBits uint32) uint32 {
	t := *pos
	s := read32(in, t>>3) << (t & 7)
	r := lead(^s)
	if r >= maxPrefix32 {
		r = streamBits(in, t+maxPrefix32, maxBits)
		t += maxPrefix32 + maxBits
	} else {
		t += r + 1
		if k != 1 {
			s <<= r + 1
			v := s >> (32 - k)
			t += k - 1
			r *= m
			if v >= 2 {
				r += v - 1
				t++
			}
		}
	}
	*pos = t
	return r
}

func dynDecomp(p agParams, b *bitBuffer, pc []int32, numSamples int, maxSize uint32) error {
	in := b.b[b.cur:]
	start := b.bit
	maxPos := uint32(b.end-b.cur) * 8
	pos := start
	mb := p.mb0
	var zmode uint32
	pc = pc[:numSamples]
	for c := 0; c < numSamples; {
		if pos >= maxPos {
			return ErrCorrupt
		}
		k := min(lg3a(mb>>qbShift), p.kb)
		m := uint32(1)<<k - 1
		n := dynGet32(in, &pos, m, k, maxSize)
		nd := n + zmode
		sign := -int32(nd&1) | 1
		pc[c] = int32((nd+1)>>1) * sign
		c++
		mb = p.pb*(n+zmode) + mb - (p.pb*mb)>>qbShift
		if n > nMaxMean {
			mb = nMeanClamped
		}
		zmode = 0
		if mb<<mmulShift < qb && c < numSamples {
			zmode = 1
			k := lead(mb) - bitOff + (mb+moff)>>mdenShift
			mz := (uint32(1)<<k - 1) & p.wb
			n := dynGet(in, &pos, mz, k)
			if uint64(c)+uint64(n) > uint64(numSamples) {
				return ErrCorrupt
			}
			clear(pc[c : c+int(n)])
			c += int(n)
			if n >= 65535 {
				zmode = 0
			}
			mb = 0
		}
	}
	b.advance(pos - start)
	if b.cur > b.end {
		return ErrCorrupt
	}
	return nil
}
