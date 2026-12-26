// ! SPDX-License-Identifier: LGPL-2.1-only
// ! Tables of mpg123 1.15.3 (layer3.c init_layer3, tabinit.c, layer2.c), copyright the mpg123
// ! project; see LICENSE.

package mpg123

import (
	_ "embed"
	"encoding/binary"
	"math"
)

//go:generate go run ./gen
//go:embed tables.bin
var tablesBin []byte

var (
	COS6_1, COS6_2 float32
	COS9           [9]float32
	aaCa, aaCs     [8]float32
	cos16          [4]float32
	cos32          [8]float32
	cos4           [1]float32
	cos64          [16]float32
	cos8           [2]float32
	cos9, cos18    [3]float32
	decwin         [512 + 32]float32
	// ! gainMem mirrors the mpg123_handle memory around gainpow2: shortLimit[9][14] (ints),
	// ! gainpow2[378], muls[27][64]. layer3's pow2gain pointer arithmetic can index past the
	// ! end of gainpow2 for extreme scalefactors; the C code then reads muls.
	gainMem [126 + 378 + 27*64 + 64]float32
	ispow   [8207]float32
	// ! pow1_1, pow2_1, pow1_2 and pow2_2 are C's [2][16] arrays laid out flat, followed by 16 zeros.
	// ! iStereo indexes row p of them with MPEG-2 intensity positions of up to 5 bits (0..31), so row 0
	// ! reads on into row 1 as in C, and row 1 reads the zeros where C reads past the array. The arrays
	// ! are file-scope statics, whose order in memory the compiler chooses, so the source does not say
	// ! what C reads there.
	pow1_1, pow2_1, pow1_2, pow2_2 [2*16 + 16]float32
	tan1_1, tan2_1, tan1_2, tan2_2 [16]float32
	tfcos12                        [3]float32
	tfcos36                        [9]float32

	win, win1 [4][36]float32
)

const gainpow2Off = 126

func init() {
	p := tablesBin
	rd := func(dst []float32) {
		for i := range dst {
			dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(p[4*i:]))
		}
		p = p[4*len(dst):]
	}
	one := func(dst *float32) { var t [1]float32; rd(t[:]); *dst = t[0] }
	rd(ispow[:])
	rd(aaCa[:])
	rd(aaCs[:])
	for i := range win {
		rd(win[i][:])
	}
	for i := range win1 {
		rd(win1[i][:])
	}
	rd(COS9[:])
	one(&COS6_1)
	one(&COS6_2)
	rd(tfcos36[:])
	rd(tfcos12[:])
	rd(cos9[:])
	rd(cos18[:])
	rd(tan1_1[:])
	rd(tan2_1[:])
	rd(tan1_2[:])
	rd(tan2_2[:])
	for _, t := range []*[2*16 + 16]float32{&pow1_1, &pow2_1, &pow1_2, &pow2_2} {
		rd(t[:2*16])
	}
	rd(cos64[:])
	rd(cos32[:])
	rd(cos16[:])
	rd(cos8[:])
	rd(cos4[:])
	rd(decwin[:])
	rd(gainMem[gainpow2Off : gainpow2Off+378])
	rd(gainMem[gainpow2Off+378 : gainpow2Off+378+27*64])
	rd(gainMem[:126])
	if len(p) != 0 {
		panic("mpg123: tables.bin size mismatch")
	}
	initLayer3Maps()
}

// ! unsorted: struct bandInfoStruct of layer3.c, filled positionally below
type bandInfoStruct struct {
	longIdx   [23]int
	longDiff  [22]int
	shortIdx  [14]int
	shortDiff [13]int
}

var bandInfo = [9]bandInfoStruct{
	{
		[23]int{0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 52, 62, 74, 90, 110, 134, 162, 196, 238, 288, 342, 418, 576},
		[22]int{4, 4, 4, 4, 4, 4, 6, 6, 8, 8, 10, 12, 16, 20, 24, 28, 34, 42, 50, 54, 76, 158},
		[14]int{0, 4 * 3, 8 * 3, 12 * 3, 16 * 3, 22 * 3, 30 * 3, 40 * 3, 52 * 3, 66 * 3, 84 * 3, 106 * 3, 136 * 3, 192 * 3},
		[13]int{4, 4, 4, 4, 6, 8, 10, 12, 14, 18, 22, 30, 56},
	},
	{
		[23]int{0, 4, 8, 12, 16, 20, 24, 30, 36, 42, 50, 60, 72, 88, 106, 128, 156, 190, 230, 276, 330, 384, 576},
		[22]int{4, 4, 4, 4, 4, 4, 6, 6, 6, 8, 10, 12, 16, 18, 22, 28, 34, 40, 46, 54, 54, 192},
		[14]int{0, 4 * 3, 8 * 3, 12 * 3, 16 * 3, 22 * 3, 28 * 3, 38 * 3, 50 * 3, 64 * 3, 80 * 3, 100 * 3, 126 * 3, 192 * 3},
		[13]int{4, 4, 4, 4, 6, 6, 10, 12, 14, 16, 20, 26, 66},
	},
	{
		[23]int{0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 54, 66, 82, 102, 126, 156, 194, 240, 296, 364, 448, 550, 576},
		[22]int{4, 4, 4, 4, 4, 4, 6, 6, 8, 10, 12, 16, 20, 24, 30, 38, 46, 56, 68, 84, 102, 26},
		[14]int{0, 4 * 3, 8 * 3, 12 * 3, 16 * 3, 22 * 3, 30 * 3, 42 * 3, 58 * 3, 78 * 3, 104 * 3, 138 * 3, 180 * 3, 192 * 3},
		[13]int{4, 4, 4, 4, 6, 8, 12, 16, 20, 26, 34, 42, 12},
	},
	{
		[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 116, 140, 168, 200, 238, 284, 336, 396, 464, 522, 576},
		[22]int{6, 6, 6, 6, 6, 6, 8, 10, 12, 14, 16, 20, 24, 28, 32, 38, 46, 52, 60, 68, 58, 54},
		[14]int{0, 4 * 3, 8 * 3, 12 * 3, 18 * 3, 24 * 3, 32 * 3, 42 * 3, 56 * 3, 74 * 3, 100 * 3, 132 * 3, 174 * 3, 192 * 3},
		[13]int{4, 4, 4, 6, 6, 8, 10, 14, 18, 26, 32, 42, 18},
	},
	{
		[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 114, 136, 162, 194, 232, 278, 332, 394, 464, 540, 576},
		[22]int{6, 6, 6, 6, 6, 6, 8, 10, 12, 14, 16, 18, 22, 26, 32, 38, 46, 54, 62, 70, 76, 36},
		[14]int{0, 4 * 3, 8 * 3, 12 * 3, 18 * 3, 26 * 3, 36 * 3, 48 * 3, 62 * 3, 80 * 3, 104 * 3, 136 * 3, 180 * 3, 192 * 3},
		[13]int{4, 4, 4, 6, 8, 10, 12, 14, 18, 24, 32, 44, 12},
	},
	{
		[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 116, 140, 168, 200, 238, 284, 336, 396, 464, 522, 576},
		[22]int{6, 6, 6, 6, 6, 6, 8, 10, 12, 14, 16, 20, 24, 28, 32, 38, 46, 52, 60, 68, 58, 54},
		[14]int{0, 4 * 3, 8 * 3, 12 * 3, 18 * 3, 26 * 3, 36 * 3, 48 * 3, 62 * 3, 80 * 3, 104 * 3, 134 * 3, 174 * 3, 192 * 3},
		[13]int{4, 4, 4, 6, 8, 10, 12, 14, 18, 24, 30, 40, 18},
	},
	{
		[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 116, 140, 168, 200, 238, 284, 336, 396, 464, 522, 576},
		[22]int{6, 6, 6, 6, 6, 6, 8, 10, 12, 14, 16, 20, 24, 28, 32, 38, 46, 52, 60, 68, 58, 54},
		[14]int{0, 12, 24, 36, 54, 78, 108, 144, 186, 240, 312, 402, 522, 576},
		[13]int{4, 4, 4, 6, 8, 10, 12, 14, 18, 24, 30, 40, 18},
	},
	{
		[23]int{0, 6, 12, 18, 24, 30, 36, 44, 54, 66, 80, 96, 116, 140, 168, 200, 238, 284, 336, 396, 464, 522, 576},
		[22]int{6, 6, 6, 6, 6, 6, 8, 10, 12, 14, 16, 20, 24, 28, 32, 38, 46, 52, 60, 68, 58, 54},
		[14]int{0, 12, 24, 36, 54, 78, 108, 144, 186, 240, 312, 402, 522, 576},
		[13]int{4, 4, 4, 6, 8, 10, 12, 14, 18, 24, 30, 40, 18},
	},
	{
		[23]int{0, 12, 24, 36, 48, 60, 72, 88, 108, 132, 160, 192, 232, 280, 336, 400, 476, 566, 568, 570, 572, 574, 576},
		[22]int{12, 12, 12, 12, 12, 12, 16, 20, 24, 28, 32, 40, 48, 56, 64, 76, 90, 2, 2, 2, 2, 2},
		[14]int{0, 24, 48, 72, 108, 156, 216, 288, 372, 480, 486, 492, 498, 576},
		[13]int{8, 8, 8, 12, 16, 20, 24, 28, 36, 2, 2, 2, 26},
	},
}

var (
	iSlen2     [256]uint32
	longLimit  [9][23]int
	mapLen     [9][3]int
	mapbuf0    [9][152]int
	mapbuf1    [9][156]int
	mapbuf2    [9][44]int
	nSlen2     [512]uint32
	shortLimit [9][14]int
)

func mapOf(j, k int) []int {
	switch k {
	case 0:
		return mapbuf0[j][:]
	case 1:
		return mapbuf1[j][:]
	}
	return mapbuf2[j][:]
}

func initLayer3Maps() {
	for j := 0; j < 9; j++ {
		bi := &bandInfo[j]
		mp := mapbuf0[j][:0]
		i, bdf := 0, 0
		for cb := 0; cb < 8; cb++ {
			mp = append(mp, bi.longDiff[bdf]>>1, i, 3, cb)
			i += bi.longDiff[bdf]
			bdf++
		}
		bdf = 3
		for cb := 3; cb < 13; cb++ {
			l := bi.shortDiff[bdf] >> 1
			bdf++
			for lwin := 0; lwin < 3; lwin++ {
				mp = append(mp, l, i+lwin, lwin, cb)
			}
			i += 6 * l
		}
		mapLen[j][0] = len(mp)

		mp = mapbuf1[j][:0]
		i = 0
		for cb := 0; cb < 13; cb++ {
			l := bi.shortDiff[cb] >> 1
			for lwin := 0; lwin < 3; lwin++ {
				mp = append(mp, l, i+lwin, lwin, cb)
			}
			i += 6 * l
		}
		mapLen[j][1] = len(mp)

		mp = mapbuf2[j][:0]
		for cb := 0; cb < 22; cb++ {
			mp = append(mp, bi.longDiff[cb]>>1, cb)
		}
		mapLen[j][2] = len(mp)
	}
	for i := 0; i < 5; i++ {
		for j := 0; j < 6; j++ {
			for k := 0; k < 6; k++ {
				iSlen2[k+j*6+i*36] = uint32(i | j<<3 | k<<6 | 3<<12)
			}
		}
	}
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			for k := 0; k < 4; k++ {
				iSlen2[k+j*4+i*16+180] = uint32(i | j<<3 | k<<6 | 4<<12)
			}
		}
	}
	for i := 0; i < 4; i++ {
		for j := 0; j < 3; j++ {
			n := j + i*3
			iSlen2[n+244] = uint32(i | j<<3 | 5<<12)
			nSlen2[n+500] = uint32(i | j<<3 | 2<<12 | 1<<15)
		}
	}
	for i := 0; i < 5; i++ {
		for j := 0; j < 5; j++ {
			for k := 0; k < 4; k++ {
				for l := 0; l < 4; l++ {
					nSlen2[l+k*4+j*16+i*80] = uint32(i | j<<3 | k<<6 | l<<9)
				}
			}
		}
	}
	for i := 0; i < 5; i++ {
		for j := 0; j < 5; j++ {
			for k := 0; k < 4; k++ {
				nSlen2[k+j*4+i*20+400] = uint32(i | j<<3 | k<<6 | 1<<12)
			}
		}
	}

	for j := 0; j < 9; j++ {
		for i := 0; i < 23; i++ {
			longLimit[j][i] = min((bandInfo[j].longIdx[i]-1+8)/18+1, sblimit)
		}
		for i := 0; i < 14; i++ {
			shortLimit[j][i] = min((bandInfo[j].shortIdx[i]-1)/18+1, sblimit)
		}
	}
}
