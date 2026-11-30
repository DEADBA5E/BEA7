package uba

import "github.com/DEADBA5E/DEADBEA7/internal/fp"

const fltEps = 0x1p-23

// ! Fields are named after their offset in the C++ object (doc/spec/03b-uba-envelope.md §1).
type UnitBeatAdjust struct {
	F08 int32
	F0c int32
	F10 int32
	F14 int32
	F18 int32
	F1c int32
	F20 int32
	F28 int64

	F30, F38, F40, F48, F50 []float64
	F58                     [][]int32

	F70 []int16
	F78 []int16
	F80 []int16

	flt *envFilters
}

func FromEnvelopes(sr, total int32, f70, f78, f80 []int16, f10 int32) *UnitBeatAdjust {
	u := &UnitBeatAdjust{}
	sr4 := sr / 4
	u.F08, u.F0c = total, sr4
	u.F1c = min(total/4, sr4*900)
	half := fp.Fcvtzs32(float64(float64(sr4) * 0.05))
	nd := max(2*int(half), 0)
	u.F30, u.F38, u.F40, u.F48, u.F50 = make([]float64, nd), make([]float64, nd), make([]float64, nd), make([]float64, nd), make([]float64, nd)
	u.F70, u.F78, u.F80 = f70, f78, f80
	u.F10 = f10
	return u
}

// ! UnitBeatAdjust::get_pdata_low @1011424c0
func (u *UnitBeatAdjust) PdataLow() []int16 { return u.F78 }

func (u *UnitBeatAdjust) integ(arr []int16, mult float64, bpm float32, pos int32) float64 {
	if !(abs32(bpm) > fltEps) {
		return -1
	}
	if pos < -3 {
		return -1
	}
	n := fp.Fcvtzs32(float64(float64(float64(u.F0c)*mult)/float64(bpm)) + 0.5)
	start := fp.Fcvtzs32(fp.FMA(float64(pos), 0.25, 0.5))
	if int32(start+n-1) > u.F1c {
		return -1
	}
	if n < 1 {
		return 0
	}
	// ! int16 sums are exact in int64 and in double, so the vector lane order does not matter.
	var s int64
	for _, v := range arr[start : start+n] {
		s += int64(v)
	}
	return float64(s)
}

// ! UnitBeatAdjust::calcLowInteg @10114073c
func (u *UnitBeatAdjust) CalcLowInteg(bpm float32, pos int32) float64 {
	return u.integ(u.F78, 30.0, bpm, pos)
}

// ! UnitBeatAdjust::calcAllInteg @101140988
func (u *UnitBeatAdjust) CalcAllInteg(bpm float32, pos int32) float64 {
	return u.integ(u.F80, 60.0, bpm, pos)
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
