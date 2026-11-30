package ba2

import (
	"math"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/fp"
	"github.com/cockroachdb/errors"
)

var (
	k0001  = math.Float64frombits(0x3f50624dd2f1a9fc)
	k0009  = math.Float64frombits(0x3f4d7dbf487fcb93)
	k011   = math.Float64frombits(0x3fbc28f5c28f5c29)
	k045   = math.Float64frombits(0x3fdccccccccccccd)
	k06    = math.Float64frombits(0x3fe3333333333333)
	k09    = math.Float64frombits(0x3feccccccccccccd)
	k11    = math.Float64frombits(0x3ff199999999999a)
	k135   = math.Float64frombits(0x3ff599999999999a)
	k165   = math.Float64frombits(0x3ffa666666666667)
	k18    = math.Float64frombits(0x3ffccccccccccccd)
	k22    = math.Float64frombits(0x400199999999999a)
	k98304 = math.Float64frombits(0x408eb851eb851eb8)
)

type UnitEnvelopeMaker struct {
	Blk      int32
	Consumed int32
	F58      []int16
	F60      []int16
	Fill     int32
	SR       int32

	Total         int32
	hp            *uba.HighPass1D
	lp1, lp2, lp5 *uba.Biquad2D

	x, y []float64
}

// ! UnitEnvelopeMaker::create @1011af4f8
func NewUnitEnvelopeMaker(sr, total int32) (*UnitEnvelopeMaker, error) {
	if !uba.SupportedRate(sr) {
		return nil, errors.New("ba2: UnitEnvelopeMaker: sample rate must be 44100 or 48000")
	}
	u := &UnitEnvelopeMaker{Blk: 128, SR: sr, Total: total}
	u.x, u.y = make([]float64, 128), make([]float64, 128)
	u.lp1 = uba.NewLowPass2D(150.0, float64(sr))
	u.lp2 = uba.NewLowPass2D(150.0, float64(sr))
	fsb := float64(sr) / float64(u.Blk)
	u.lp5 = uba.NewLowPass2D(5.0, fsb)
	u.hp = uba.NewHighPass1D(0.5, fsb)
	nblk := max((total+u.Blk-1)/u.Blk, 0)
	u.F58, u.F60 = make([]int16, nblk), make([]int16, nblk)
	return u, nil
}

func FromEnvelope(env []int16, sr, total int32) (*UnitEnvelopeMaker, error) {
	u, err := NewUnitEnvelopeMaker(sr, total)
	if err != nil {
		return nil, err
	}
	copy(u.F58, env)
	return u, nil
}

func (u *UnitEnvelopeMaker) processBlock() {
	x := u.x[:u.Fill]
	y := u.y[:u.Fill]
	u.lp1.Operate(x, y)
	u.lp2.Operate(y, y)
	e := u.lp5.Step(math.Abs(y[0]))
	h := u.hp.Step(e)
	idx := (u.Consumed - u.Fill) / u.Blk
	// ! strh keeps the low 16 bits of the saturated int32.
	u.F58[idx] = int16(fp.Fcvtzs32(h))
	u.Fill = 0
}

// ! UnitEnvelopeMaker::putSample @1011af704
func (u *UnitEnvelopeMaker) PutSample(buf []int16, n int32) {
	if buf == nil {
		return
	}
	j := int32(0)
	for j < n {
		w9 := n - j + u.Fill
		w3 := min(u.Blk, w9)
		cnt := w3 - u.Fill
		for i := int32(0); i < cnt; i++ {
			l, r := float64(buf[2*(j+i)]), float64(buf[2*(j+i)+1])
			u.x[u.Fill+i] = (r + l) * 0.5
		}
		u.Consumed += cnt
		u.Fill = w3
		if u.Blk <= w9 || u.Consumed >= u.Total {
			u.processBlock()
		}
		j += cnt
		if u.Consumed >= u.Total {
			return
		}
	}
}

func uemLastLE(P []int32, key int32) int {
	lo, hi := 0, len(P)-1
	if len(P) >= 1 {
		for {
			mid := lo + (hi-lo)/2
			if P[mid] > key {
				hi = mid - 1
			} else {
				lo = mid + 1
			}
			if !(hi >= lo) {
				break
			}
		}
	}
	return max(hi, 0)
}

func nearest(P []int32, key int64) int {
	lo, hi := 0, len(P)-1
	if len(P) >= 1 {
		for {
			mid := lo + (hi-lo)/2
			if mid == 0 {
				if int64(P[0]) > key {
					hi = -1
				} else {
					lo = mid + 1
				}
			} else {
				m2 := (int64(P[mid-1]) + int64(P[mid])) / 2
				if key < m2 {
					hi = mid - 1
				} else {
					lo = mid + 1
				}
			}
			if hi < lo {
				break
			}
		}
	}
	return max(hi, 0)
}

var ErrNoPeaks = errors.New("ba2: UnitEnvelopeMaker::analyze with empty peak list (the app dereferences NULL)")

func fmax(a, b float64) float64 {
	if a >= b {
		return a
	}
	return b
}

// ! UnitEnvelopeMaker::analyze @1011afa1c
func (u *UnitEnvelopeMaker) Analyze(bpm float32, beats []BeatInfo, varied bool) ([]BeatInfo, error) {
	if !(bpm > 0) {
		return beats, nil
	}
	N := len(beats)
	if N < 2 {
		return beats, nil
	}
	blk, total := u.Blk, u.Total
	dBlk, dSR := float64(blk), float64(u.SR)
	invBlk := 1.0 / dBlk
	d15 := float64(float64(beats[0].Pos) * invBlk)
	d10 := float64(float64(float64(dSR*k0009)*float64(beats[0].Iv)) * invBlk)
	early := d15 > d10
	toP := func(b BeatInfo) int32 { return fp.Fcvtzs32(float64(b.Pos)/dBlk + 0.5) }
	toIV := func(b BeatInfo) float64 { return float64(float64(float64(b.Iv)*k0001)*dSR) / dBlk }
	P := make([]int32, 0, N)
	IV := make([]float64, 0, N)
	if early {
		P = append(P, 1)
		IV = append(IV, toIV(beats[0]))
		for _, b := range beats[:N-1] {
			P, IV = append(P, toP(b)), append(IV, toIV(b))
		}
	} else {
		for _, b := range beats {
			P, IV = append(P, toP(b)), append(IV, toIV(b))
		}
	}
	nblk := (total + blk - 1) / blk
	if P[0] < 1 {
		P[0] = 1
	}
	P0 := P[0]

	env, out := u.F58, u.F60
	var Q []int32
	if nblk > 1 {

		var m, v int32
		idx := 0
		flag := false
		var s, cnt int64
		for i := 0; i < int(nblk)-1; i++ {
			a, b := int32(env[i]), int32(env[i+1])
			if flag {
				if m < b {
					m, idx = b, i+1
				}
				v = m
			} else {
				t := m
				if a > b {
					t = b
				}
				if t >= b {
					m, flag = t, false
					continue
				}
				m, idx, v = b, i+1, b
			}
			if b != 0 && !(float64(v)/float64(b) > 1.5) {
				flag = true
				continue
			}
			flag = false
			out[idx] = int16(m)
			if v > 0 {
				s += int64(v)
				cnt++
			}
			m = b
		}
		thr := int32(0)
		if cnt > 0 {
			thr = fp.Sxth(s / cnt)
		}
		for jj := int32(1); jj < nblk; jj++ {
			if thr > int32(out[jj]) {
				out[jj] = 0
			} else {
				Q = append(Q, jj)
			}
		}
	}

	var c1, c2 int32
	var A, B []int32
	if len(Q) >= 3 {
		for i := 0; i < len(Q)-2; i++ {
			d1 := Q[i+1] - Q[i]
			iv := IV[uemLastLE(P, Q[i])]
			d2 := Q[i+2] - Q[i+1]
			T := func(k float64) int32 { return fp.Fcvtzs32(float64(iv * k)) }
			if T(2.25) < d1 && d1 <= T(2.75) {
				if (T(k135) < d2 && d2 <= T(k165)) || (T(k18) < d2 && d2 <= T(k22)) {
					c2++
					B = append(B, Q[i])
				}
			}
			if T(k135) < d1 && d1 <= T(k165) {
				c1++
				A = append(A, Q[i])
			} else if T(k09) < d1 {
				t11 := T(k11)
				if d1 <= t11 && T(k09) < d2 && d2 <= t11 {
					c1--
				}
			}
		}
	}
	W := fp.Fcvtzs32(fp.FMA(float64(dSR*k011), invBlk, 0.5))

	shifted := false
	if !varied {
		spb := float64(dSR*60.0) / float64(dBlk*float64(bpm))
		Lst := Q
		if c2 >= 11 {
			Lst = B
		} else if c1 >= 81 {
			Lst = A
		}
		q4 := fp.Fcvtzs32(float64(spb * 0.25))
		far := int32(0)
		for _, x := range Lst {
			key := x - W
			k := nearest(P, int64(key))
			d := int64(P[k] - key)
			if d < 0 {
				d = -d
			}
			if d > int64(q4) {
				far++
			}
		}
		if far > int32(len(Lst))/2 {
			half := fp.Fcvtzs32(float64(spb*0.5) + 0.5)
			if float64(spb*k045)+0.5 >= float64(P0) {
				for i := range P {
					P[i] += half
				}
			} else {
				for i := range P {
					P[i] -= half
				}
			}
			if P[0] <= 0 {
				P[0] = 1
			}
			shifted = true
		}
	}

	if len(Q) == 0 {
		return beats, ErrNoPeaks
	}
	var score [4]float64
	q0 := Q[0]
	m0 := min(q0, W)
	iv0 := IV[uemLastLE(P, q0)]
	t09, t11 := fp.Fcvtzs32(fp.FMA(iv0, k09, 0.5)), fp.Fcvtzs32(fp.FMA(iv0, k11, 0.5))
	t18, t22 := fp.Fcvtzs32(fp.FMA(iv0, k18, 0.5)), fp.Fcvtzs32(fp.FMA(iv0, k22, 0.5))
	v0 := float64(out[q0])
	d := int32(0)
	if len(Q) >= 2 {
		d = Q[1] - q0
	}
	if t09 <= d && d <= t11 {
		score[nearest(P, int64(q0-m0))&3] = v0 + v0
	}
	if t18 <= d && d <= t22 {
		score[nearest(P, int64(q0-m0))&3] = v0 + v0
	}
	d = 0
	if len(Q) >= 3 {
		d = Q[2] - q0
	}
	if t09 <= d && d <= t11 {
		score[nearest(P, int64(q0-m0))&3] = v0 + v0
	}
	mx := v0
	for _, q := range Q[1:] {
		mx = fmax(mx, float64(out[q]))
	}
	if len(Q) >= 3 {
		thr06 := float64(mx * k06)
		for k := 1; k < len(Q)-1; k++ {
			q := Q[k]
			iv := IV[uemLastLE(P, q)]
			if float64(q)-float64(Q[k-1]) > float64(iv*7.0) {
				u22, u18 := fp.Fcvtzs32(fp.FMA(iv, k22, 0.5)), fp.Fcvtzs32(fp.FMA(iv, k18, 0.5))
				dd := Q[k+1] - q
				v := float64(out[q])
				if (u18 <= dd && dd <= u22) || thr06 < v {
					score[nearest(P, int64(q)-int64(W))&3] += v
				}
			}
		}
	}
	if c2 >= 11 {
		for _, x := range B {
			score[nearest(P, int64(x)-int64(W))&3] += k98304
		}
	} else if c1 >= 81 {
		for _, x := range A {
			score[nearest(P, int64(x)-int64(W))&3] += k98304
		}
	}
	d0 := fmax(score[0], 0.0)
	best := int32(0)
	if d0 < score[1] {
		best, d0 = 1, score[1]
	}
	if d0 < score[2] {
		best = 2
	}
	d0 = fmax(d0, score[2])
	if d0 < score[3] {
		best = 3
	}
	if fmax(d0, score[3]) == 0.0 {
		best = int32(nearest(P, int64(q0)) & 3)
	}
	R := 4 - best
	off := int32(0)
	if shifted {
		if early {
			if len(P) < 3 {
				return beats, errors.New("ba2: UnitEnvelopeMaker::analyze: shifted list has fewer than 3 positions (the binary reads past the vector)")
			}
			off = blk*P[2] - beats[1].Pos
			R = (1 - best) & 3
		} else {
			off = blk*P[1] - beats[1].Pos
		}
	} else if early {
		R = (1 - best) & 3
	}
	for k := range beats {
		beats[k].Pos += off
		beats[k].C = ((R + int32(k)) & 3) + 1
	}

	last := beats[len(beats)-1]
	if last.Pos < total {
		nxt := last.Pos + fp.Fcvtzs32(fp.FMA(float64(last.Iv), float64(k0001*dSR), 0.5))
		if nxt < total {
			beats = append(beats, BeatInfo{Band: last.Band, C: last.C%4 + 1, F4: last.F4, Flag: last.Flag, Iv: last.Iv, Pos: nxt})
		}
	} else {
		beats = beats[:len(beats)-1]
	}
	first := beats[0]
	if first.Pos < 0 {
		beats = beats[1:]
	} else {
		dd := fp.Fcvtzs32(fp.FMA(float64(dSR*k0001), float64(first.Iv), 0.5))
		if first.Pos >= dd {
			nb := BeatInfo{Band: first.Band, C: (first.C+2)%4 + 1, F4: first.F4, Flag: first.Flag, Iv: first.Iv, Pos: first.Pos - dd}
			beats = append([]BeatInfo{nb}, beats...)
		}
	}
	return beats, nil
}
