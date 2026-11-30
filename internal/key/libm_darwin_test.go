//go:build darwin && arm64 && cgo

package key

import (
	"math"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/fp/applelibm"
)

func TestLibmTables(t *testing.T) {
	t.Run("apple", func(t *testing.T) {
		for _, tc := range []struct {
			check func(t *testing.T)
			name  string
		}{
			{check: func(t *testing.T) {
				for k, want := range log10fTab {
					if got := math.Float32bits(applelibm.Log10f(float32(k + 1))); got != want {
						t.Errorf("log10f(%d) = %08x, table %08x", k+1, got, want)
					}
				}
			}, name: "log10f"},
			{check: func(t *testing.T) {
				if got := math.Float32bits(float32(applelibm.Sin(math.Pi / 512))); got != sinPi512 {
					t.Errorf("sin(pi/512) = %08x, table %08x", got, sinPi512)
				}
			}, name: "sin"},
			{check: func(t *testing.T) {
				step := f32bits(0x3daaaaab)
				for i, want := range exp2fTab {
					if got := math.Float32bits(applelibm.Exp2f(float32(float32(i) * step))); got != want {
						t.Errorf("exp2f(%d*step) = %08x, table %08x", i, got, want)
					}
				}
			}, name: "exp2f"},
			{check: func(t *testing.T) {
				for k, want := range lpf0Tab {
					sr8 := float32(float64(k.sr) * 0.125)
					f0 := float32(float32(float32(k.div)*5) / sr8)
					if got := math.Float32bits(float32(applelibm.Exp(float64(f0) * -6.283185307179586))); got != want {
						t.Errorf("lpf0 %+v = %08x, table %08x", k, got, want)
					}
				}
			}, name: "lpf0"},
			{check: func(t *testing.T) {
				for k, want := range lpf1Tab {
					fs := float32(float32(float64(k.sr)*0.125) / float32(k.div))
					if got := math.Float32bits(applelibm.Tanf(float32(math.Pi / float64(fs)))); got != want {
						t.Errorf("lpf1 %+v = %08x, table %08x", k, got, want)
					}
				}
			}, name: "lpf1"},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
}

func TestHanning(t *testing.T) {
	if testing.Short() {
		t.Skip("every window length up to 16384 against Apple cos")
	}
	t.Run("apple-cos", func(t *testing.T) {
		for _, tc := range []struct {
			n    int
			name string
		}{{n: 16384, name: "16384"}} {
			t.Run(tc.name, func(t *testing.T) {
				const twoPi = 6.283185307179586
				bad, diff64 := 0, 0
				for n := 1; n <= tc.n; n++ {
					w := make([]float32, n)
					hanning(n, w)
					N1 := float64(n + 1)
					nv := n &^ 3
					xs := make([]float64, n)
					for i := 1; i <= n; i++ {
						if i <= nv {
							xs[i-1] = float64(float64(i) * (twoPi / N1))
						} else {
							xs[i-1] = float64(float64(float64(i)*twoPi) * (1.0 / N1))
						}
					}
					cs := make([]float64, n)
					applelibm.CosSlice(xs, cs)
					for i := range xs {
						if cos64(xs[i]) != cs[i] {
							diff64++
						}
						if want := float32(math.FMA(-cs[i], 0.5, 0.5)); want != w[i] {
							if bad < 5 {
								t.Errorf("n=%d i=%d: %g, want %g", n, i+1, w[i], want)
							}
							bad++
						}
					}
				}
				t.Logf("cos64 != Apple cos on %d inputs (no float window affected)", diff64)
				if bad > 0 {
					t.Fatalf("%d window values differ", bad)
				}
			})
		}
	})
}
