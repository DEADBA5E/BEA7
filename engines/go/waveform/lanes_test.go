package waveform

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func outputs(count, n int) [][]float64 {
	o := make([][]float64, count)
	for i := range o {
		o[i] = make([]float64, n)
	}
	return o
}

// ! Each lockstep kernel is its filters run one at a time, bit for bit, across blocks with stretches of silence
// ! long enough for the state to decay into the flushed range.
func TestLanes(t *testing.T) {
	const n, blocks = 40000, 6
	rng := rand.New(rand.NewPCG(3, 5))
	in := make([]float64, n*blocks)
	for i := range in {
		if (i/80000)%2 == 0 || i%100003 == 0 {
			in[i] = rng.Float64() - 0.5
		}
	}
	bank := func() (f []*biquad) {
		for _, i := range []int{0, 1, 3, 5, 9} {
			q := design(filterSpecs[i], 44100)
			f = append(f, &q)
		}
		return f
	}
	t.Run("kernels", func(t *testing.T) {
		for _, tc := range []struct {
			from   []int
			name   string
			run    func(f []*biquad, in []float64) [][]float64
			stored []int
		}{
			{from: []int{-1, -1, 1, -1, 3}, name: "pairs", run: func(f []*biquad, in []float64) [][]float64 {
				o := outputs(3, len(in))
				lanesPairs(f[0], f[1], f[2], f[3], f[4], in, o[0], o[1], o[2])
				return o
			}, stored: []int{0, 2, 4}},
			{from: []int{-1, 0, 1, 2}, name: "cascade", run: func(f []*biquad, in []float64) [][]float64 {
				o := outputs(1, len(in))
				lanesCascade(f[0], f[1], f[2], f[3], in, o[0])
				return o
			}, stored: []int{3}},
			{from: []int{-1, -1, -1, 2}, name: "pair", run: func(f []*biquad, in []float64) [][]float64 {
				o := outputs(3, len(in))
				lanesPair(f[0], f[1], f[2], f[3], in, o[0], o[1], o[2])
				return o
			}, stored: []int{0, 1, 3}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				one, lock := bank(), bank()
				for b := range blocks {
					x := in[b*n:][:n]
					var want [][]float64
					y := make([][]float64, len(tc.from))
					for i, from := range tc.from {
						src := x
						if from >= 0 {
							src = y[from]
						}
						y[i] = make([]float64, n)
						for j, v := range src {
							y[i][j] = one[i].step(v)
						}
						if slices.Contains(tc.stored, i) {
							want = append(want, y[i])
						}
					}
					got := tc.run(lock, x)
					for o := range want {
						for j, v := range want[o] {
							if math.Float64bits(got[o][j]) != math.Float64bits(v) {
								t.Fatalf("block %d output %d sample %d: %x, want %x", b, o, j, math.Float64bits(got[o][j]), math.Float64bits(v))
							}
						}
					}
				}
			})
		}
	})
}
