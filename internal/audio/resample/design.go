package resample

import (
	"math"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/fp"
)

const Taps = 29

type Filter struct {
	Coef     []float32
	Down, Up int
	In, Out  int
	Phase    []int32
}

// ! SamplingFunctionSRC<Float2>::init @0x1028b02a4
func params(in, out int) (cut, beta float64) {
	f := math.Float64frombits
	switch {
	case in == 44100 && out == 48000:
		return f(0x3fe147ae147ae148), 8
	case in == 44100 && out == 96000, in == 44100 && out == 88200:
		return f(0x3fe28f5c28f5c28f), 10
	case in == 48000 && out == 44100:
		return f(0x3fe0a3d70a3d70a4), 8
	case in == 48000 && out == 96000:
		return f(0x3fdccccccccccccd), 10
	case in == 96000 && out == 44100, in == 88200 && out == 44100:
		return f(0x3fe199999999999a), 6
	case in == 96000 && out == 48000:
		return f(0x3fde147ae147ae14), 10
	case in == 44100 && (out == 176400 || out == 192000):
		return f(0x3fdeb851eb851eb8), 9
	}
	return f(0x3fdccccccccccccd), 12
}

var (
	cache   = map[[2]int]*Filter{}
	cacheMu sync.Mutex
)

// ! c_src<Float2>::init_kaiser @0x1028b0554 and initIdxAndIrForKaiser @0x1028b2254
func NewFilter(in, out int) (*Filter, error) {
	if in < 8000 || in > 200000 || out < 8000 || out > 200000 || in%50 != 0 || out%50 != 0 {
		return nil, errors.Newf("resample: unsupported rates %d -> %d", in, out)
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if f := cache[[2]int{in, out}]; f != nil {
		return f, nil
	}
	cut, beta := params(in, out)
	up, down := out/50, in/50
	fc := cut / float64(max(up, down))
	n := up * Taps
	h := kaiserSinc(n, fc, beta)
	f := &Filter{Coef: make([]float32, up*Taps), Down: down, In: in, Out: out, Phase: make([]int32, up), Up: up}
	upf := float64(up)
	for p := 0; p < up; p++ {
		ph := int32(down * p / up)
		f.Phase[p] = ph
		for j := 0; j < Taps; j++ {
			idx := up*(j+int(ph)) + up + ^(down * p)
			f.Coef[p*Taps+j] = float32(float64(h[idx]*upf) * 1.0)
		}
	}
	cache[[2]int{in, out}] = f
	return f, nil
}

func kaiserSinc(n int, fc, beta float64) []float64 {
	h := make([]float64, n)
	c2pi := float64(fc * 6.283185307179586)
	twofc := fc + fc
	inv := 1.0 / float64(n-1)
	d := inv + inv
	halfb := float64(beta * 0.5)
	var r [22]float64
	var pb [22]float64
	for j := range 22 {
		fact := 1.0
		for k := 2; k <= j; k++ {
			fact = float64(fact * float64(k)) // ! exact: all partial products of 2..21 fit in 53 bits
		}
		r[j] = 1.0 / float64(fact*fact)
		pb[j] = powInt(halfb, 2*j)
	}
	half := n >> 1
	for k := range n {
		m := k - half
		sv := twofc
		if m != 0 {
			fm := float64(m)
			sv = sinCR(float64(c2pi*fm)) / float64(fm*3.141592653589793)
		}
		x := float64(float64(k) * d)
		t := x + -1.0
		u := fp.FMA(x, t, -t) // ! FNMSUB d0 = x*t - t
		s := float64(math.Sqrt(1.0-u) * halfb)
		var s1, s2 float64
		for j := range 22 {
			s1 = fp.FMA(r[j], powInt(s, 2*j), s1)
			s2 = fp.FMA(r[j], pb[j], s2)
		}
		h[k] = float64(s1*sv) / s2
	}
	return h
}
