// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Port of mpg123 1.15.3 layer3.c and getbits.h (generic float decoder), copyright the mpg123
// ! project (initially written by Michael Hipp); see LICENSE. The antialias butterflies use the
// ! fused-multiply-add pattern of rekordbox's bundled arm64 build (doc/spec/08-mpg123.md §2).

package mpg123

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

func (h *Handle) getbits(n int) uint32 {
	w := h.bsspace[h.wordpointer:]
	rval := uint64(w[0])<<16 | uint64(w[1])<<8 | uint64(w[2])
	rval <<= uint(h.bitindex)
	rval &= 0xffffff
	h.bitindex += n
	rval >>= uint(24 - n)
	h.wordpointer += h.bitindex >> 3
	h.bitindex &= 7
	return uint32(rval)
}

func (h *Handle) getbitsFast(n int) uint32 {
	w := h.bsspace[h.wordpointer:]
	t := uint64(uint8(w[0] << uint(h.bitindex)))
	t |= (uint64(w[1]) << uint(h.bitindex)) >> 8
	t <<= uint(n)
	t >>= 8
	h.bitindex += n
	h.wordpointer += h.bitindex >> 3
	h.bitindex &= 7
	return uint32(t)
}

func (h *Handle) get1bit() uint32 {
	u := uint8(h.bsspace[h.wordpointer] << uint(h.bitindex))
	h.bitindex++
	h.wordpointer += h.bitindex >> 3
	h.bitindex &= 7
	return uint32(u >> 7)
}

func (h *Handle) backbits(n int) {
	h.bitindex -= n
	h.wordpointer += h.bitindex >> 3 // ! arithmetic shift, as in C on these targets
	h.bitindex &= 7
}

func (h *Handle) skipbits(n int) { h.getbits(n) }

func (h *Handle) getbitoffset() int { return (-h.bitindex) & 7 }

func (h *Handle) getbyte() uint8 {
	b := h.bsspace[h.wordpointer]
	h.wordpointer++
	return b
}

type grInfo struct {
	bigValues         uint32
	blockType         uint32
	count1tableSelect uint32
	fullGain          [3]int
	maxb              uint32
	maxband           [3]int
	maxbandl          int
	mixedBlockFlag    uint32
	part2_3Length     uint32
	pow2gain          int
	preflag           uint32
	region1start      uint32
	region2start      uint32
	scalefacCompress  uint32
	scalefacScale     uint32
	scfsi             int
	tableSelect       [3]uint32
}

type sideInfo struct {
	ch            [2]struct{ gr [2]grInfo }
	mainDataBegin uint32
	privateBits   uint32
}

func (h *Handle) getSideInfo(si *sideInfo, stereo, msStereo, sfreq, single int) int {
	powdiff := 0
	if single == singleMix {
		powdiff = 4
	}
	tabs := [2][5]int{{2, 9, 5, 3, 4}, {1, 8, 1, 2, 9}}
	tab := tabs[h.lsf]

	si.mainDataBegin = h.getbits(tab[1])
	if si.mainDataBegin > h.bitreservoir {
		h.backbits(tab[1])
		if h.lsf == 0 {
			h.bsspace[h.wordpointer] = byte(h.bitreservoir >> 1)
			h.bsspace[h.wordpointer+1] = byte((h.bitreservoir & 1) << 7)
		} else {
			h.bsspace[h.wordpointer] = byte(h.bitreservoir)
		}
		clear(h.bsspace[h.wordpointer+2 : h.wordpointer+h.ssize])
		si.mainDataBegin = h.getbits(tab[1])
	}
	ep := 0
	if h.errorProtection != 0 {
		ep = 2
	}
	h.bitreservoir = h.bitreservoir + uint32(h.framesize-h.ssize-ep)
	lim := uint32(255)
	if h.lsf == 0 {
		lim = 511
	}
	if h.bitreservoir > lim {
		h.bitreservoir = lim
	}

	if stereo == 1 {
		si.privateBits = h.getbitsFast(tab[2])
	} else {
		si.privateBits = h.getbitsFast(tab[3])
	}
	if h.lsf == 0 {
		for ch := 0; ch < stereo; ch++ {
			si.ch[ch].gr[0].scfsi = -1
			si.ch[ch].gr[1].scfsi = int(h.getbitsFast(4))
		}
	}
	for gr := 0; gr < tab[0]; gr++ {
		for ch := 0; ch < stereo; ch++ {
			g := &si.ch[ch].gr[gr]
			g.part2_3Length = h.getbits(12)
			g.bigValues = h.getbits(9)
			if g.bigValues > 288 {
				g.bigValues = 288
			}
			g.pow2gain = gainpow2Off + 256 - int(h.getbitsFast(8)) + powdiff
			if msStereo != 0 {
				g.pow2gain += 2
			}
			g.scalefacCompress = h.getbits(tab[4])
			if h.get1bit() != 0 {
				g.blockType = h.getbitsFast(2)
				g.mixedBlockFlag = h.get1bit()
				g.tableSelect[0] = h.getbitsFast(5)
				g.tableSelect[1] = h.getbitsFast(5)
				g.tableSelect[2] = 0
				for i := 0; i < 3; i++ {
					g.fullGain[i] = g.pow2gain + int(h.getbitsFast(3)<<3)
				}
				if g.blockType == 0 {
					return 1
				}
				if (h.lsf == 0 || g.blockType == 2) && h.mpeg25 == 0 {
					g.region1start = 36 >> 1
					g.region2start = 576 >> 1
				} else {
					if h.mpeg25 != 0 {
						r0c := 7
						if g.blockType == 2 && g.mixedBlockFlag == 0 {
							r0c = 5
						}
						r1c := 20 - r0c
						g.region1start = uint32(bandInfo[sfreq].longIdx[r0c+1] >> 1)
						g.region2start = uint32(bandInfo[sfreq].longIdx[r0c+1+r1c+1] >> 1)
					} else {
						g.region1start = 54 >> 1
						g.region2start = 576 >> 1
					}
				}
			} else {
				for i := 0; i < 3; i++ {
					g.tableSelect[i] = h.getbitsFast(5)
				}
				r0c := int(h.getbitsFast(4))
				r1c := int(h.getbitsFast(3))
				g.region1start = uint32(bandInfo[sfreq].longIdx[r0c+1] >> 1)
				if r0c+1+r1c+1 > 22 {
					g.region2start = 576 >> 1
				} else {
					g.region2start = uint32(bandInfo[sfreq].longIdx[r0c+1+r1c+1] >> 1)
				}
				g.blockType = 0
				g.mixedBlockFlag = 0
			}
			if h.lsf == 0 {
				g.preflag = h.get1bit()
			}
			g.scalefacScale = h.get1bit()
			g.count1tableSelect = h.get1bit()
		}
	}
	return 0
}

var slen1 = [2][16]int{
	{0, 0, 0, 0, 3, 1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4},
	{0, 1, 2, 3, 0, 1, 2, 3, 1, 2, 3, 1, 2, 3, 2, 3},
}

func (h *Handle) getScaleFactors1(scf []int, g *grInfo) int {
	num0 := slen1[0][g.scalefacCompress]
	num1 := slen1[1][g.scalefacCompress]
	p := 0
	put := func(v int) { scf[p] = v; p++ }
	var numbits int
	if g.blockType == 2 {
		i := 18
		numbits = (num0 + num1) * 18
		if g.mixedBlockFlag != 0 {
			for i = 8; i > 0; i-- {
				put(int(h.getbitsFast(num0)))
			}
			i = 9
			numbits -= num0
		}
		for ; i > 0; i-- {
			put(int(h.getbitsFast(num0)))
		}
		for i = 18; i > 0; i-- {
			put(int(h.getbitsFast(num1)))
		}
		put(0)
		put(0)
		put(0)
	} else {
		scfsi := g.scfsi
		if scfsi < 0 {
			for i := 11; i > 0; i-- {
				put(int(h.getbitsFast(num0)))
			}
			for i := 10; i > 0; i-- {
				put(int(h.getbitsFast(num1)))
			}
			numbits = (num0+num1)*10 + num0
			put(0)
		} else {
			numbits = 0
			if scfsi&0x8 == 0 {
				for i := 0; i < 6; i++ {
					put(int(h.getbitsFast(num0)))
				}
				numbits += num0 * 6
			} else {
				p += 6
			}
			if scfsi&0x4 == 0 {
				for i := 0; i < 5; i++ {
					put(int(h.getbitsFast(num0)))
				}
				numbits += num0 * 5
			} else {
				p += 5
			}
			if scfsi&0x2 == 0 {
				for i := 0; i < 5; i++ {
					put(int(h.getbitsFast(num1)))
				}
				numbits += num1 * 5
			} else {
				p += 5
			}
			if scfsi&0x1 == 0 {
				for i := 0; i < 5; i++ {
					put(int(h.getbitsFast(num1)))
				}
				numbits += num1 * 5
			} else {
				p += 5
			}
			put(0)
		}
	}
	return numbits
}

var stab = [3][6][4]int{
	{{6, 5, 5, 5}, {6, 5, 7, 3}, {11, 10, 0, 0}, {7, 7, 7, 0}, {6, 6, 6, 3}, {8, 8, 5, 0}},
	{{9, 9, 9, 9}, {9, 9, 12, 6}, {18, 18, 0, 0}, {12, 12, 12, 0}, {12, 9, 9, 6}, {15, 12, 9, 0}},
	{{6, 9, 9, 9}, {6, 9, 12, 6}, {15, 18, 0, 0}, {6, 15, 12, 0}, {6, 12, 9, 6}, {6, 18, 9, 0}},
}

func (h *Handle) getScaleFactors2(scf []int, g *grInfo, iStereo int) int {
	var slen uint32
	if iStereo != 0 {
		slen = iSlen2[g.scalefacCompress>>1]
	} else {
		slen = nSlen2[g.scalefacCompress]
	}
	g.preflag = (slen >> 15) & 1
	n := 0
	if g.blockType == 2 {
		n++
		if g.mixedBlockFlag != 0 {
			n++
		}
	}
	pnt := stab[n][(slen>>12)&7]
	p, numbits := 0, 0
	for i := 0; i < 4; i++ {
		num := int(slen & 7)
		slen >>= 3
		if num != 0 {
			for j := 0; j < pnt[i]; j++ {
				scf[p] = int(h.getbitsFast(num))
				p++
			}
			numbits += pnt[i] * num
		} else {
			for j := 0; j < pnt[i]; j++ {
				scf[p] = 0
				p++
			}
		}
	}
	n = (n << 1) + 1
	for i := 0; i < n; i++ {
		scf[p] = 0
		p++
	}
	return numbits
}

var pretabChoice = [2][22]int{
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 3, 3, 3, 2, 0},
}

const bitshift = 56

// ! dequantizeSample is III_dequantize_sample. xr is hybridIn starting at the channel; it has
// ! room for a few values past 576 (xrpnt may overrun by up to 4 in count1 decoding).
func (h *Handle) dequantizeSample(xr []float32, scf []int, g *grInfo, sfreq, part2bits int) int {
	shift := uint(1 + g.scalefacScale)
	xrpnt := 0
	var l [3]int
	part2remain := int(g.part2_3Length) - part2bits
	sp := 0

	num := h.getbitoffset()
	mask := int64(uint64(h.getbits(num)) << bitshift)
	mask <<= uint(8 - num)
	part2remain -= num

	refresh := func() {
		for num < bitshift {
			mask |= int64(uint64(h.getbyte()) << uint(bitshift-num))
			num += 8
			part2remain -= 8
		}
	}

	bv := int(g.bigValues)
	region1 := int(g.region1start)
	region2 := int(g.region2start)
	l3 := ((576 >> 1) - bv) >> 1
	if bv <= region1 {
		l[0], l[1], l[2] = bv, 0, 0
	} else {
		l[0] = region1
		if bv <= region2 {
			l[1] = bv - l[0]
			l[2] = 0
		} else {
			l[1] = region2 - l[0]
			l[2] = bv - region2
		}
	}

	decodePair := func(tab []int16) (int, int) {
		vi := 0
		var y int
		for {
			y = int(tab[vi])
			vi++
			if y >= 0 {
				break
			}
			if mask < 0 {
				vi -= y
			}
			num--
			mask <<= 1
		}
		return y >> 4, y & 0xf
	}

	value := func(x int, linbits uint, v float32) (float32, bool) {
		if x == 15 && linbits != 0 {
			refresh()
			x += int(uint64(mask) >> (bitshift + 8 - linbits))
			num -= int(linbits) + 1
			mask <<= linbits
			var r float32
			if mask < 0 {
				r = float32(-ispow[x] * v)
			} else {
				r = float32(ispow[x] * v)
			}
			mask <<= 1
			return r, true
		} else if x != 0 {
			var r float32
			if mask < 0 {
				r = float32(-ispow[x] * v)
			} else {
				r = float32(ispow[x] * v)
			}
			num--
			mask <<= 1
			return r, true
		}
		return 0, false
	}

	if g.blockType == 2 {
		var max [4]int
		if g.mixedBlockFlag != 0 {
		}
		step, lwin, cb := 0, 3, 0
		var v float32
		var m []int
		var mi, me int
		if g.mixedBlockFlag != 0 {
			max = [4]int{2, 2, 2, -1}
			m, me = mapOf(sfreq, 0), mapLen[sfreq][0]
		} else {
			max = [4]int{-1, -1, -1, -1}
			m, me = mapOf(sfreq, 1), mapLen[sfreq][1]
		}
		mc := 0
		for i := 0; i < 2; i++ {
			lp := l[i]
			hh := &ht[g.tableSelect[i]]
			for ; lp != 0; lp, mc = lp-1, mc-1 {
				if mc == 0 {
					mc = m[mi]
					xrpnt = m[mi+1]
					lwin = m[mi+2]
					cb = m[mi+3]
					mi += 4
					if lwin == 3 {
						v = gainMem[g.pow2gain+(scf[sp]<<shift)]
						sp++
						step = 1
					} else {
						v = gainMem[g.fullGain[lwin]+(scf[sp]<<shift)]
						sp++
						step = 3
					}
				}
				refresh()
				x, y := decodePair(hh.table)
				if r, nz := value(x, hh.linbits, v); nz {
					max[lwin] = cb
					xr[xrpnt] = r
				} else {
					xr[xrpnt] = 0
				}
				xrpnt += step
				if r, nz := value(y, hh.linbits, v); nz {
					max[lwin] = cb
					xr[xrpnt] = r
				} else {
					xr[xrpnt] = 0
				}
				xrpnt += step
			}
		}
		for ; l3 != 0 && part2remain+num > 0; l3-- {
			if !(xrpnt < sblimit*sslimit+5) {
				return 2
			}
			tab := htc[g.count1tableSelect].table
			refresh()
			vi := 0
			var a int16
			for {
				a = tab[vi]
				vi++
				if a >= 0 {
					break
				}
				if mask < 0 {
					vi -= int(a)
				}
				num--
				mask <<= 1
			}
			if part2remain+num <= 0 {
				num -= part2remain + num
				break
			}
			for i := 0; i < 4; i++ {
				if i&1 == 0 {
					if mc == 0 {
						mc = m[mi]
						xrpnt = m[mi+1]
						lwin = m[mi+2]
						cb = m[mi+3]
						mi += 4
						if lwin == 3 {
							v = gainMem[g.pow2gain+(scf[sp]<<shift)]
							sp++
							step = 1
						} else {
							v = gainMem[g.fullGain[lwin]+(scf[sp]<<shift)]
							sp++
							step = 3
						}
					}
					mc--
				}
				if a&(0x8>>i) != 0 {
					max[lwin] = cb
					if part2remain+num <= 0 {
						break
					}
					if mask < 0 {
						xr[xrpnt] = -v
					} else {
						xr[xrpnt] = v
					}
					num--
					mask <<= 1
				} else {
					xr[xrpnt] = 0
				}
				xrpnt += step
			}
		}
		if lwin < 3 {
			for {
				for ; mc > 0; mc-- {
					xr[xrpnt] = 0
					xrpnt += 3
					xr[xrpnt] = 0
					xrpnt += 3
				}
				if mi >= me {
					break
				}
				mc = m[mi]
				xrpnt = m[mi+1]
				mi += 2
				z := m[mi]
				mi++
				if z == 0 {
					break
				}
				mi++
			}
		}
		g.maxband[0] = max[0] + 1
		g.maxband[1] = max[1] + 1
		g.maxband[2] = max[2] + 1
		g.maxbandl = max[3] + 1
		rmax := max[0]
		if max[1] > rmax {
			rmax = max[1]
		}
		if max[2] > rmax {
			rmax = max[2]
		}
		rmax++
		if rmax != 0 {
			g.maxb = uint32(shortLimit[sfreq][rmax])
		} else {
			g.maxb = uint32(longLimit[sfreq][max[3]+1])
		}
	} else {
		pretab := pretabChoice[g.preflag][:]
		pi := 0
		max := -1
		cb := 0
		m := mapOf(sfreq, 2)
		mi := 0
		var v float32
		mc := 0
		for i := 0; i < 3; i++ {
			lp := l[i]
			hh := &ht[g.tableSelect[i]]
			for ; lp != 0; lp, mc = lp-1, mc-1 {
				if mc == 0 {
					mc = m[mi]
					cb = m[mi+1]
					mi += 2
					v = gainMem[g.pow2gain+((scf[sp]+pretab[pi])<<shift)]
					sp++
					pi++
				}
				refresh()
				x, y := decodePair(hh.table)
				if r, nz := value(x, hh.linbits, v); nz {
					max = cb
					xr[xrpnt] = r
				} else {
					xr[xrpnt] = 0
				}
				xrpnt++
				if r, nz := value(y, hh.linbits, v); nz {
					max = cb
					xr[xrpnt] = r
				} else {
					xr[xrpnt] = 0
				}
				xrpnt++
			}
		}
		for ; l3 != 0 && part2remain+num > 0; l3-- {
			tab := htc[g.count1tableSelect].table
			refresh()
			vi := 0
			var a int16
			for {
				a = tab[vi]
				vi++
				if a >= 0 {
					break
				}
				if mask < 0 {
					vi -= int(a)
				}
				num--
				mask <<= 1
			}
			if part2remain+num <= 0 {
				num -= part2remain + num
				break
			}
			for i := 0; i < 4; i++ {
				if i&1 == 0 {
					if mc == 0 {
						mc = m[mi]
						cb = m[mi+1]
						mi += 2
						v = gainMem[g.pow2gain+((scf[sp]+pretab[pi])<<shift)]
						sp++
						pi++
					}
					mc--
				}
				if a&(0x8>>i) != 0 {
					max = cb
					if part2remain+num <= 0 {
						break
					}
					if mask < 0 {
						xr[xrpnt] = -v
					} else {
						xr[xrpnt] = v
					}
					xrpnt++
					num--
					mask <<= 1
				} else {
					xr[xrpnt] = 0
					xrpnt++
				}
			}
		}
		g.maxbandl = max + 1
		g.maxb = uint32(longLimit[sfreq][g.maxbandl])
	}

	part2remain += num
	h.backbits(num)
	num = 0
	for xrpnt < sblimit*sslimit {
		xr[xrpnt] = 0
		xrpnt++
	}
	for part2remain > 16 {
		h.skipbits(16)
		part2remain -= 16
	}
	if part2remain > 0 {
		h.skipbits(part2remain)
	} else if part2remain < 0 {
		return 1
	}
	return 0
}

func iStereo(xr0, xr1 []float32, scalefac []int, g *grInfo, sfreq, msStereo, lsf int) {
	bi := &bandInfo[sfreq]
	var tab1, tab2 []float32
	tab := lsf + int(g.scalefacCompress)&lsf
	switch tab {
	case 0:
		if msStereo != 0 {
			tab1, tab2 = tan1_2[:], tan2_2[:]
		} else {
			tab1, tab2 = tan1_1[:], tan2_1[:]
		}
	default:
		p := tab - 1
		if msStereo != 0 {
			tab1, tab2 = pow1_2[p][:], pow2_2[p][:]
		} else {
			tab1, tab2 = pow1_1[p][:], pow2_1[p][:]
		}
	}
	apply := func(idx, sb, stride int, isP int) {
		t1, t2 := tab1[isP], tab2[isP]
		for ; sb > 0; sb, idx = sb-1, idx+stride {
			v := xr0[idx]
			xr0[idx] = float32(v * t1)
			xr1[idx] = float32(v * t2)
		}
	}
	mixed := int(g.mixedBlockFlag)
	if g.blockType == 2 {
		doL := mixed != 0
		for lwin := 0; lwin < 3; lwin++ {
			sfb := g.maxband[lwin]
			if sfb > 3 {
				doL = false
			}
			for ; sfb < 12; sfb++ {
				isP := scalefac[sfb*3+lwin-mixed]
				if isP != 7 {
					apply(bi.shortIdx[sfb]+lwin, bi.shortDiff[sfb], 3, isP)
				}
			}
			isP := scalefac[11*3+lwin-mixed]
			if isP != 7 {
				apply(bi.shortIdx[12]+lwin, bi.shortDiff[12], 3, isP)
			}
		}
		if doL {
			sfb := g.maxbandl
			if sfb > 21 {
				return
			}
			idx := bi.longIdx[sfb]
			for ; sfb < 8; sfb++ {
				sb := bi.longDiff[sfb]
				isP := scalefac[sfb]
				if isP != 7 {
					apply(idx, sb, 1, isP)
				}
				idx += sb
			}
		}
	} else {
		sfb := g.maxbandl
		if sfb > 21 {
			return
		}
		idx := bi.longIdx[sfb]
		for ; sfb < 21; sfb++ {
			sb := bi.longDiff[sfb]
			isP := scalefac[sfb]
			if isP != 7 {
				apply(idx, sb, 1, isP)
			}
			idx += sb
		}
		isP := scalefac[20]
		if isP != 7 {
			apply(idx, bi.longDiff[21], 1, isP)
		}
	}
}

func antialias(xr []float32, g *grInfo) {
	var sblim int
	if g.blockType == 2 {
		if g.mixedBlockFlag == 0 {
			return
		}
		sblim = 1
	} else {
		sblim = int(g.maxb) - 1
	}
	x1 := sslimit
	for sb := sblim; sb > 0; sb, x1 = sb-1, x1+10 {
		x2 := x1
		for ss := 7; ss >= 0; ss-- {
			k := 7 - ss
			x2--
			bu, bd := xr[x2], xr[x1]
			cs, ca := aaCs[k], aaCa[k]
			// ! *xr2 = fmaf(bu, cs, -(bd*ca)); *xr1 = fmaf(bd, cs, bu*ca) (ss >= 6) or fmaf(bu, ca, bd*cs)
			r2, ok := fp.FMA32Try(bu, cs, -float32(bd*ca))
			if !ok {
				r2 = fp.FMA32(bu, cs, -float32(bd*ca))
			}
			var r1 float32
			if ss >= 6 {
				if r1, ok = fp.FMA32Try(bd, cs, float32(bu*ca)); !ok {
					r1 = fp.FMA32(bd, cs, float32(bu*ca))
				}
			} else {
				if r1, ok = fp.FMA32Try(bu, ca, float32(bd*cs)); !ok {
					r1 = fp.FMA32(bu, ca, float32(bd*cs))
				}
			}
			xr[x2], xr[x1] = r2, r1
			x1++
		}
	}
}

func (h *Handle) hybrid(fsIn []float32, tsOut []float32, ch int, g *grInfo) {
	b := h.hybridBlc[ch]
	rawout1 := h.hybridBlock[b][ch][:]
	b = -b + 1
	rawout2 := h.hybridBlock[b][ch][:]
	h.hybridBlc[ch] = b
	ts := 0
	r := 0
	sb := 0
	if g.mixedBlockFlag != 0 {
		sb = 2
		dct36(fsIn[0:], rawout1[0:], rawout2[0:], win[0][:], tsOut[0:])
		dct36(fsIn[18:], rawout1[18:], rawout2[18:], win1[0][:], tsOut[1:])
		r += 36
		ts += 2
	}
	bt := g.blockType
	maxb := int(g.maxb)
	if bt == 2 {
		for ; sb < maxb; sb, ts, r = sb+2, ts+2, r+36 {
			dct12(fsIn[sb*18:], rawout1[r:], rawout2[r:], win[2][:], tsOut[ts:])
			dct12(fsIn[(sb+1)*18:], rawout1[r+18:], rawout2[r+18:], win1[2][:], tsOut[ts+1:])
		}
	} else {
		for ; sb < maxb; sb, ts, r = sb+2, ts+2, r+36 {
			dct36(fsIn[sb*18:], rawout1[r:], rawout2[r:], win[bt][:], tsOut[ts:])
			dct36(fsIn[(sb+1)*18:], rawout1[r+18:], rawout2[r+18:], win1[bt][:], tsOut[ts+1:])
		}
	}
	for ; sb < sblimit; sb, ts = sb+1, ts+1 {
		for i := 0; i < sslimit; i++ {
			tsOut[ts+i*sblimit] = rawout1[r]
			rawout2[r] = 0
			r++
		}
	}
}

func (h *Handle) doLayer3() {
	var si sideInfo
	stereo := h.stereo
	single := h.single
	sfreq := h.sfreq
	var stereo1 int
	if stereo == 1 {
		stereo1 = 1
		single = singleLeft
	} else if single != singleStereo {
		stereo1 = 1
	} else {
		stereo1 = 2
	}
	msStereo, iSt := 0, 0
	if h.mode == mdJoint {
		msStereo = (h.modeExt & 2) >> 1
		iSt = h.modeExt & 1
	}
	granules := 2
	if h.lsf != 0 {
		granules = 1
	}
	if h.getSideInfo(&si, stereo, msStereo, sfreq, single) != 0 {
		return
	}
	h.setPointer(int(si.mainDataBegin))

	const n = sblimit * sslimit
	in0 := h.l3scratch[0:]
	in1 := h.l3scratch[n:]
	out := h.l3scratch[2*n : 4*n]
	for gr := 0; gr < granules; gr++ {
		{
			g := &si.ch[0].gr[gr]
			var part2bits int
			if h.lsf != 0 {
				part2bits = h.getScaleFactors2(h.scalefacs[0:], g, 0)
			} else {
				part2bits = h.getScaleFactors1(h.scalefacs[0:], g)
			}
			if h.dequantizeSample(in0, h.scalefacs[0:], g, sfreq, part2bits) != 0 {
				return
			}
		}
		if stereo == 2 {
			g := &si.ch[1].gr[gr]
			var part2bits int
			if h.lsf != 0 {
				part2bits = h.getScaleFactors2(h.scalefacs[39:], g, iSt)
			} else {
				part2bits = h.getScaleFactors1(h.scalefacs[39:], g)
			}
			if h.dequantizeSample(in1, h.scalefacs[39:], g, sfreq, part2bits) != 0 {
				return
			}
			if msStereo != 0 {
				maxb := si.ch[0].gr[gr].maxb
				if si.ch[1].gr[gr].maxb > maxb {
					maxb = si.ch[1].gr[gr].maxb
				}
				for i := 0; i < sslimit*int(maxb); i++ {
					t0, t1 := in0[i], in1[i]
					in0[i] = t0 + t1
					in1[i] = t0 - t1
				}
			}
			if iSt != 0 {
				iStereo(in0, in1, h.scalefacs[39:], g, sfreq, msStereo, h.lsf)
			}
			if msStereo != 0 || iSt != 0 || single == singleMix {
				if g.maxb > si.ch[0].gr[gr].maxb {
					si.ch[0].gr[gr].maxb = g.maxb
				} else {
					g.maxb = si.ch[0].gr[gr].maxb
				}
			}
			switch single {
			case singleMix:
				for i := 0; i < sslimit*int(g.maxb); i++ {
					in0[i] = in0[i] + in1[i]
				}
			case 1:
				for i := 0; i < sslimit*int(g.maxb); i++ {
					in0[i] = in1[i]
				}
			}
		}
		for ch := 0; ch < stereo1; ch++ {
			g := &si.ch[ch].gr[gr]
			xr := h.l3scratch[ch*n:]
			antialias(xr, g)
			h.hybrid(xr, out[ch*n:], ch, g)
		}
		for ss := 0; ss < sslimit; ss++ {
			if single != singleStereo {
				h.synthMono(out[ss*sblimit : ss*sblimit+sblimit])
			} else {
				h.synthStereo(out[ss*sblimit:ss*sblimit+sblimit], out[n+ss*sblimit:n+ss*sblimit+sblimit])
			}
		}
	}
}
