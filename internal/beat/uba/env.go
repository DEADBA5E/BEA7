package uba

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

var (
	dblEps = math.Float64frombits(0x3CB0000000000000)
	k005   = math.Float64frombits(0x3FA999999999999A)
	k015   = math.Float64frombits(0x3FC3333333333333)
	k02    = math.Float64frombits(0x3FC999999999999A)
	k04    = math.Float64frombits(0x3FD999999999999A)
	k32767 = math.Float64frombits(0x40DFFFC000000000)
	km04   = math.Float64frombits(0xBFD999999999999A)
)

type envFilters struct {
	f88 *Biquad2D
	f90 *Biquad2D
	f98 *Biquad2D
	fa0 *Biquad2D
	fa8 *Biquad2D

	t, x []float64
}

// ! UnitBeatAdjust::create @10113da98
func Create(sr, total int32) (*UnitBeatAdjust, error) {
	if err := checkRate(sr); err != nil {
		return nil, err
	}
	u := &UnitBeatAdjust{}
	sr4 := sr / 4
	u.F08, u.F0c = total, sr4
	u.F1c = min(total/4, fp.Wrap32(int64(sr4)*900))
	n16 := int(u.F1c) + 1
	u.F70, u.F78, u.F80 = make([]int16, n16), make([]int16, n16), make([]int16, n16)
	half := fp.Fcvtzs32(float64(float64(sr4) * k005))
	nd := max(2*int(half), 0)
	u.F30, u.F38, u.F40, u.F48, u.F50 = make([]float64, nd), make([]float64, nd), make([]float64, nd), make([]float64, nd), make([]float64, nd)
	fs := float64(sr4)
	u.flt = &envFilters{
		f88: NewHighPass2D(2000, fs),
		f90: NewLowPass2D(1000, fs),
		f98: NewLowPass2D(100, fs),
		fa0: NewLowPass2D(25, fs),
		fa8: NewLowPass2D(1000, fs),
	}
	return u, nil
}

func envToI16(y float64) int16 {
	switch {
	case y >= 0 && y <= k32767:
		return int16(fp.Fcvtzs32(y))
	case y > k32767:
		return 32767
	}
	return 0
}

// ! UnitBeatAdjust::putSample @10113dd34
func (u *UnitBeatAdjust) PutSample(buf []int16, nFrames int32) {
	if buf == nil || nFrames < 1 {
		return
	}
	n := nFrames
	rem := fp.Wrap32(int64(u.F08) - 4*int64(u.F10))
	var nproc int32
	if rem >= n {
		nproc = n
	} else {
		nproc = rem / 4 * 4
	}
	lim := fp.Wrap32((int64(u.F0c)*900 - int64(u.F10)) * 4)
	nproc = min(nproc, lim)
	if nproc < 1 {
		return
	}
	k := int((nproc + 3) / 4)
	f := u.flt
	if cap(f.x) < k {
		f.x, f.t = make([]float64, k), make([]float64, k)
	}
	x, t := f.x[:k], f.t[:k]
	for i := range x {
		l, r := float64(buf[8*i]), float64(buf[8*i+1])
		x[i] = (r + l) * 0.5
	}
	i0 := int(u.F10)
	if i0+k > len(u.F70) {
		panic("uba: putSample would overrun envelope (should be impossible)")
	}

	f.f88.Operate(x, t)
	absAll(t)
	f.f90.Operate(t, t)
	for i, v := range t {
		u.F70[i0+i] = envToI16(v)
	}

	f.f98.Operate(x, t)
	absAll(t)
	f.fa0.Operate(t, t)
	for i, v := range t {
		u.F78[i0+i] = envToI16(v)
	}

	copy(t, x)
	absAll(t)
	f.fa8.Operate(t, t)
	for i, v := range t {
		u.F80[i0+i] = envToI16(v)
	}
	u.F10 = int32(i0 + k)
}

func absAll(x []float64) {
	for i, v := range x {
		x[i] = math.Abs(v)
	}
}

// ! Analyzer::create @10116fe04 stores (sr & 0xffff) / 75 at Analyzer+0x18, not sr/100
func AnalyzerBlockLen(sr int32) int32 { return (sr & 0xFFFF) / 75 }

// ! Analyzer::setSample @1011700ac
func (u *UnitBeatAdjust) FeedAnalyzerBlocks(inter []int16, total, sr int32) {
	blk := AnalyzerBlockLen(sr)
	for s := int32(0); s < total; s += blk {
		n := min(blk, total-s)
		u.PutSample(inter[2*int(s):2*int(s+n)], n)
	}
}

// ! UnitBeatAdjust::manageWave @10113fe3c
func (u *UnitBeatAdjust) ManageWave(n, idx int32, out float64) float64 {
	if n < 1 || idx < 0 || int(idx) >= len(u.F58) {
		return out
	}
	half := fp.Fcvtzs32(float64(float64(u.F0c) * k005))
	vec := u.F58[idx]
	m := min(int32(len(vec)), n)
	W := fp.Wrap32(2 * int64(half))
	acc := u.F30
	if half >= 1 {
		clear(acc[:max(W, 1)])
	}
	if m >= 3 {
		for j := int32(1); j < m-1; j++ {
			p := vec[j]
			s := fp.Wrap32(int64(p) - int64(half))
			if s < 0 {
				continue
			}
			e := fp.Wrap32(int64(p) + int64(half))
			ln := fp.Wrap32(int64(e) - int64(s))
			if ln <= 0 || u.F1c < e {
				continue
			}
			if !(ln >= 1 && ln <= W && ln <= u.F1c) {
				continue
			}
			for i := int32(0); i < W; i++ {
				acc[i] = acc[i] + float64(u.F70[s+i])
			}
		}
	}
	if half >= 1 {
		mx := acc[0]
		for _, v := range acc[1:W] {
			if v > mx {
				mx = v
			}
		}
		return max(0.0, mx)
	}
	return out
}

// ! Analyzer::getOffsetCalc @1011866c4
func GetOffsetCalc(beatsPos []int32, bpm float32, sr int32, u *UnitBeatAdjust) (off int32, ok bool) {
	N := len(beatsPos)
	if N == 0 {
		return 0, false
	}
	M := N - 1
	A := make([]float64, N)
	D := make([]float64, N)
	for k := 0; k < M; k++ {
		v := u.CalcLowInteg(bpm, beatsPos[k])
		A[k] = v
		if k != 0 && v < 0.0 {
			A[k] = A[k-1]
		}
	}
	mx := 0.0
	for k := 0; k < M; k++ {
		mx = fp.Fmaxnm(mx, A[k])
	}
	res, r1 := -1, -1
	final, haveFinal := 0, false
	if math.Abs(mx) > dblEps {
		inv := 1.0 / mx
		for k := 0; k < M; k++ {
			A[k] = A[k] * inv
		}
	}
	D[0] = 0.0
	if N < 3 {
		final, haveFinal = -1, true
	} else {
		for k := 1; k < M; k++ {
			D[k] = A[k] - A[k-1]
		}
		flag := false
		c11, c12 := 0, 0
		low3 := func(i int) bool { return A[i] < k02 && A[i+1] < k02 && A[i+2] < k02 }
		drop := func(i int) bool { return D[i] < km04 && D[i+1] < k02 && D[i+2] < k02 }
		const (
			actTail = iota
			actHit
			actInc
		)
	loop:
		for i := 0; ; {
			act := actTail
			switch {
			case i == 0:
				if A[0] > k04 {
					r1, res = 0, 0
					act = actHit
				}
			case flag:
				if A[i] > k04 || (A[i] > k02 && A[i+1] > k02 && A[i+2] > k02) {
					act = actHit
				} else {
					flag = true
				}
			default:
				if A[i] > k02 && D[i] > k015 {
					if c12 > 32 || r1 < 0 {
						res = i
					}
					c12 = 0
					r1 = i
					if c11 > 11 {
						final, haveFinal = r1, true
						break loop
					}
					act = actInc
				} else {
					flag = false
				}
			}
			if act == actHit {
				if c11 > 11 {
					final, haveFinal = r1, true
					break loop
				}
				act = actInc
			}
			if act == actInc {
				c11++
				flag = true
			}
			if low3(i) || drop(i) {
				c11 = 0
				flag = false
				c12++
			}
			i++
			if i == N-2 {
				break
			}
		}
		if !haveFinal {
			if c11 > 12 {
				final = r1
			} else {
				final = res
			}
		}
	}
	w8 := max(final, 0) - 4
	o := fp.Fcvtzs32(float64(float64(float64(sr)*60.0)*float64(w8)) / float64(bpm))
	return max(o, 0), true
}
