// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Port of mpg123 1.15.3 layer1.c and layer2.c, copyright the mpg123 project (initially written
// ! by Michael Hipp); see LICENSE. The arithmetic is single products only (no fusable chains),
// ! so the source operations are reproduced as written.

package mpg123

const scaleBlock = 12

var grp3tab, grp5tab, grp9tab []int

func init() {
	base := [3][9]int{{1, 0, 2}, {17, 18, 0, 19, 20}, {21, 1, 22, 23, 0, 24, 25, 2, 26}}
	tablen := [3]int{3, 5, 9}
	var tabs [3][]int
	for i := 0; i < 3; i++ {
		n := tablen[i]
		for j := 0; j < n; j++ {
			for k := 0; k < n; k++ {
				for l := 0; l < n; l++ {
					tabs[i] = append(tabs[i], base[i][l], base[i][k], base[i][j])
				}
			}
		}
	}
	// ! static int grp_3tab[32*3], grp_5tab[128*3], grp_9tab[1024*3]: zero beyond the used part
	pad := func(t []int, n int) []int { return append(t, make([]int, n-len(t))...) }
	grp3tab, grp5tab, grp9tab = pad(tabs[0], 32*3), pad(tabs[1], 128*3), pad(tabs[2], 1024*3)
}

func muls(k, m int) float32 { return gainMem[gainpow2Off+378+k*64+m] }

func (h *Handle) doLayer1() {
	stereo := h.stereo
	single := h.single
	jsbound := 32
	if h.mode == mdJoint {
		jsbound = (h.modeExt << 2) + 4
	}
	if stereo == 1 || single == singleMix {
		single = singleLeft
	}
	var balloc [2 * sblimit]int
	var scaleIndex [2 * sblimit]int

	ba, sca := 0, 0
	if stereo == 2 {
		for i := 0; i < jsbound; i++ {
			balloc[ba] = int(h.getbits(4))
			balloc[ba+1] = int(h.getbits(4))
			ba += 2
		}
		for i := jsbound; i < sblimit; i++ {
			balloc[ba] = int(h.getbits(4))
			ba++
		}
		ba = 0
		for i := 0; i < jsbound; i++ {
			for c := 0; c < 2; c++ {
				if balloc[ba] != 0 {
					scaleIndex[sca] = int(h.getbits(6))
					sca++
				}
				ba++
			}
		}
		for i := jsbound; i < sblimit; i++ {
			if balloc[ba] != 0 {
				scaleIndex[sca] = int(h.getbits(6))
				scaleIndex[sca+1] = int(h.getbits(6))
				sca += 2
			}
			ba++
		}
	} else {
		for i := 0; i < sblimit; i++ {
			balloc[i] = int(h.getbits(4))
		}
		for i := 0; i < sblimit; i++ {
			if balloc[i] != 0 {
				scaleIndex[sca] = int(h.getbits(6))
				sca++
			}
		}
	}
	f := &h.l1fraction
	for blk := 0; blk < scaleBlock; blk++ {

		var smpb [2 * sblimit]int
		sca, ba = 0, 0
		s := 0
		if stereo == 2 {
			for i := 0; i < jsbound; i++ {
				for c := 0; c < 2; c++ {
					if n := balloc[ba]; n != 0 {
						smpb[s] = int(h.getbits(n + 1))
						s++
					}
					ba++
				}
			}
			for i := jsbound; i < sblimit; i++ {
				if n := balloc[ba]; n != 0 {
					smpb[s] = int(h.getbits(n + 1))
					s++
				}
				ba++
			}
			ba, s = 0, 0
			for i := 0; i < jsbound; i++ {
				for c := 0; c < 2; c++ {
					if n := balloc[ba]; n != 0 {
						f[c][i] = float32(float32((-1<<n)+smpb[s]+1) * muls(n+1, scaleIndex[sca]))
						s++
						sca++
					} else {
						f[c][i] = 0
					}
					ba++
				}
			}
			for i := jsbound; i < sblimit; i++ {
				if n := balloc[ba]; n != 0 {
					samp := float32((-1 << n) + smpb[s] + 1)
					s++
					f[0][i] = float32(samp * muls(n+1, scaleIndex[sca]))
					f[1][i] = float32(samp * muls(n+1, scaleIndex[sca+1]))
					sca += 2
				} else {
					f[0][i], f[1][i] = 0, 0
				}
				ba++
			}
		} else {
			for i := 0; i < sblimit; i++ {
				if n := balloc[i]; n != 0 {
					smpb[s] = int(h.getbits(n + 1))
					s++
				}
			}
			s = 0
			for i := 0; i < sblimit; i++ {
				if n := balloc[i]; n != 0 {
					f[0][i] = float32(float32((-1<<n)+smpb[s]+1) * muls(n+1, scaleIndex[sca]))
					s++
					sca++
				} else {
					f[0][i] = 0
				}
			}
		}
		if single != singleStereo {
			h.synthMono(f[single][:])
		} else {
			h.synthStereo(f[0][:], f[1][:])
		}
	}
}

var l2translate = [3][2][16]int{
	{{0, 2, 2, 2, 2, 2, 2, 0, 0, 0, 1, 1, 1, 1, 1, 0}, {0, 2, 2, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0}},
	{{0, 2, 2, 2, 2, 2, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0}, {0, 2, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
	{{0, 3, 3, 3, 3, 3, 3, 0, 0, 0, 1, 1, 1, 1, 1, 0}, {0, 3, 3, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0}},
}
var l2tables = [5][]alTable{alloc0, alloc1, alloc2, alloc3, alloc4}
var l2sblims = [5]int{27, 30, 8, 12, 30}

func (h *Handle) doLayer2() {
	stereo := h.stereo
	single := h.single

	var table int
	if h.sfreq >= 3 {
		table = 4
	} else {
		table = l2translate[h.sfreq][2-stereo][h.bitrateIndex]
	}
	alloc := l2tables[table]
	sbl := l2sblims[table]
	jsbound := sbl
	if h.mode == mdJoint {
		jsbound = (h.modeExt << 2) + 4
	}
	if jsbound > sbl {
		jsbound = sbl
	}
	if stereo == 1 || single == singleMix {
		single = singleLeft
	}
	var bitAlloc [64]int
	var scale [192]int

	{
		st := stereo - 1
		sblimit2 := sbl << uint(st)
		var scfsiBuf [64]int
		a1 := 0
		b, sc := 0, 0
		if st != 0 {
			for i := jsbound; i > 0; i-- {
				step := int(alloc[a1].bits)
				bitAlloc[b] = int(int8(h.getbits(step)))
				bitAlloc[b+1] = int(int8(h.getbits(step)))
				b += 2
				a1 += 1 << uint(step)
			}
			for i := sbl - jsbound; i > 0; i-- {
				step := int(alloc[a1].bits)
				bitAlloc[b] = int(int8(h.getbits(step)))
				bitAlloc[b+1] = bitAlloc[b]
				b += 2
				a1 += 1 << uint(step)
			}
			for i := 0; i < sblimit2; i++ {
				if bitAlloc[i] != 0 {
					scfsiBuf[sc] = int(int8(h.getbitsFast(2)))
					sc++
				}
			}
		} else {
			for i := sbl; i > 0; i-- {
				step := int(alloc[a1].bits)
				bitAlloc[b] = int(int8(h.getbits(step)))
				b++
				a1 += 1 << uint(step)
			}
			for i := 0; i < sbl; i++ {
				if bitAlloc[i] != 0 {
					scfsiBuf[sc] = int(int8(h.getbitsFast(2)))
					sc++
				}
			}
		}
		s, sc2 := 0, 0
		for i := 0; i < sblimit2; i++ {
			if bitAlloc[i] == 0 {
				continue
			}
			switch scfsiBuf[sc2] {
			case 0:
				scale[s] = int(h.getbitsFast(6))
				scale[s+1] = int(h.getbitsFast(6))
				scale[s+2] = int(h.getbitsFast(6))
			case 1:
				v := int(h.getbitsFast(6))
				scale[s], scale[s+1] = v, v
				scale[s+2] = int(h.getbitsFast(6))
			case 2:
				v := int(h.getbitsFast(6))
				scale[s], scale[s+1], scale[s+2] = v, v, v
			default:
				scale[s] = int(h.getbitsFast(6))
				v := int(h.getbitsFast(6))
				scale[s+1], scale[s+2] = v, v
			}
			sc2++
			s += 3
		}
	}

	fr := &h.l2fraction
	grp := func(d int) []int {
		switch d {
		case 3:
			return grp3tab
		case 5:
			return grp5tab
		}
		return grp9tab
	}
	for blk := 0; blk < scaleBlock; blk++ {
		x1 := blk >> 2

		a1 := 0
		bita := 0
		sc := 0
		for i := 0; i < jsbound; i++ {
			step := int(alloc[a1].bits)
			for j := 0; j < stereo; j++ {
				if ba := bitAlloc[bita]; ba != 0 {
					a2 := alloc[a1+ba]
					k := int(a2.bits)
					if d1 := int(a2.d); d1 < 0 {
						cm := muls(k, scale[sc+x1])
						fr[j][0][i] = float32(float32(int(h.getbits(k))+d1) * cm)
						fr[j][1][i] = float32(float32(int(h.getbits(k))+d1) * cm)
						fr[j][2][i] = float32(float32(int(h.getbits(k))+d1) * cm)
					} else {
						m := scale[sc+x1]
						idx := int(h.getbits(k))
						t := grp(d1)[3*idx:]
						fr[j][0][i] = muls(t[0], m)
						fr[j][1][i] = muls(t[1], m)
						fr[j][2][i] = muls(t[2], m)
					}
					sc += 3
				} else {
					fr[j][0][i], fr[j][1][i], fr[j][2][i] = 0, 0, 0
				}
				bita++
			}
			a1 += 1 << uint(step)
		}
		for i := jsbound; i < sbl; i++ {
			step := int(alloc[a1].bits)
			bita++
			if ba := bitAlloc[bita]; ba != 0 {
				a2 := alloc[a1+ba]
				k := int(a2.bits)
				if d1 := int(a2.d); d1 < 0 {
					v0 := float32(int(h.getbits(k)) + d1)
					v1 := float32(int(h.getbits(k)) + d1)
					v2 := float32(int(h.getbits(k)) + d1)
					cm := muls(k, scale[sc+x1+3])
					fr[1][0][i] = float32(v0 * cm)
					fr[1][1][i] = float32(v1 * cm)
					fr[1][2][i] = float32(v2 * cm)
					cm = muls(k, scale[sc+x1])
					fr[0][0][i] = float32(v0 * cm)
					fr[0][1][i] = float32(v1 * cm)
					fr[0][2][i] = float32(v2 * cm)
				} else {
					m1, m2 := scale[sc+x1], scale[sc+x1+3]
					idx := int(h.getbits(k))
					t := grp(d1)[3*idx:]
					fr[0][0][i], fr[1][0][i] = muls(t[0], m1), muls(t[0], m2)
					fr[0][1][i], fr[1][1][i] = muls(t[1], m1), muls(t[1], m2)
					fr[0][2][i], fr[1][2][i] = muls(t[2], m1), muls(t[2], m2)
				}
				sc += 6
			} else {
				for j := 0; j < 2; j++ {
					fr[j][0][i], fr[j][1][i], fr[j][2][i] = 0, 0, 0
				}
			}
			bita++
			a1 += 1 << uint(step)
		}
		for i := sbl; i < sblimit; i++ {
			for j := 0; j < stereo; j++ {
				fr[j][0][i], fr[j][1][i], fr[j][2][i] = 0, 0, 0
			}
		}
		for j := 0; j < 3; j++ {
			if single != singleStereo {
				h.synthMono(fr[single][j][:])
			} else {
				h.synthStereo(fr[0][j][:], fr[1][j][:])
			}
		}
	}
}
