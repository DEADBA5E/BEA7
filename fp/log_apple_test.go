//go:build darwin && arm64 && cgo

package fp

import (
	"math"
	"math/rand"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/fp/applelibm"
)

func TestAppleLog(t *testing.T) {
	t.Run("sample", func(t *testing.T) {
		for _, tc := range []struct {
			n    int
			name string
		}{{n: 1 << 14, name: "digest-inputs"}} {
			t.Run(tc.name, func(t *testing.T) {
				x := digestInputs(false, tc.n)
				y := make([]float64, len(x))
				applelibm.LogSlice(x, y)
				for i, v := range x {
					if g := Log(v); math.Float64bits(g) != math.Float64bits(y[i]) {
						t.Fatalf("Log(%#x) = %#x, Apple %#x", math.Float64bits(v), math.Float64bits(g), math.Float64bits(y[i]))
					}
				}
			})
		}
	})
	t.Run("ranges", func(t *testing.T) {
		if testing.Short() {
			t.Skip("tens of millions of inputs")
		}
		for _, tc := range []struct {
			chunks int
			gen    func(r *rand.Rand, c int, x []float64)
			name   string
			scaled bool
		}{
			{chunks: 200, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64())
				}
			}, name: "random-bits", scaled: true},
			{chunks: 200, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64() & 0x7fefffffffffffff)
				}
			}, name: "positive", scaled: true},
			{chunks: 400, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Pow(10, -12+22*r.Float64())
				}
			}, name: "magnitudes", scaled: true},
			{chunks: 400, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Pow(10, -8+8.7*r.Float64())
				}
			}, name: "loudness-energies", scaled: true},
			{chunks: 20, gen: func(r *rand.Rand, c int, x []float64) {
				for i := range x {
					x[i] = math.Float64frombits(r.Uint64() & (1<<52 - 1))
				}
			}, name: "subnormal", scaled: true},
			{chunks: 2048 + 129, gen: func(r *rand.Rand, c int, x []float64) {
				var base uint64
				if c < 2048 {
					base = uint64(c) << 52
				} else {
					k := uint64(c - 2048)
					base = 0x3ff0000000000000 + (2*k-1)<<44
					if k == 0 {
						base = 0x3ff0000000000000 + 0x7f<<44
					}
				}
				for i := range x {
					x[i] = math.Float64frombits(base + uint64(i) - uint64(len(x)/2))
				}
			}, name: "boundaries", scaled: false},
		} {
			t.Run(tc.name, func(t *testing.T) { compareApple(t, scaled(tc.chunks, tc.scaled), Log, applelibm.LogSlice, tc.gen) })
		}
	})
	t.Run("digest", func(t *testing.T) {
		if testing.Short() {
			t.Skip("4M inputs")
		}
		x := digestInputs(false, 1<<22)
		y := make([]float64, len(x))
		applelibm.LogSlice(x, y)
		i := 0
		if got := digestOf(x, func(float64) float64 { i++; return y[i-1] }); got != logDigest {
			t.Errorf("Apple digest %s, want %s", got, logDigest)
		}
	})
}
