//go:build darwin && arm64 && cgo

package fp

import (
	"math"
	"os"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/fp/applelibm"
)

func cosMismatches(t *testing.T, xs []float64) {
	t.Helper()
	want := make([]float64, len(xs))
	applelibm.CosSlice(xs, want)
	bad := 0
	for i, x := range xs {
		if got := Cos(x); math.Float64bits(got) != math.Float64bits(want[i]) {
			if bad++; bad <= 5 {
				t.Errorf("cos(%x) = %x, Apple %x", math.Float64bits(x), math.Float64bits(got), math.Float64bits(want[i]))
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d inputs differ from Apple cos", bad, len(xs))
	}
}

func cosSweep(t *testing.T, stride uint32) {
	t.Helper()
	step := f64(0x3f1921fb54442d18)
	xs := make([]float64, 0, 1<<20)
	for u := uint32(0); u <= 0x47000000; u += stride {
		xs = append(xs, float64(float64(math.Float32frombits(u))*step))
		if len(xs) == cap(xs) {
			cosMismatches(t, xs)
			xs = xs[:0]
		}
	}
	for v := range 32768 {
		xs = append(xs, float64(float64(v)*step))
	}
	xs = append(xs, 0, math.Pi, -1, 1e5, -4, 0x1p-30)
	cosMismatches(t, xs)
}

// ! Inputs float32(v) * 2pi/65536 for v up to 32768 (create3BandsZoomWaveData; the integers are
// ! create3BandsWholeWaveData's).
// ! The filter frequencies times 2pi of analyzer::WaveCreator (doc/spec/16-waveform-color.md).
var waveformOmegas = []uint64{0x4083a28c59d5433b, 0x4093a28c59d5433b, 0x40988b2f704a9409, 0x409d73d286bfe4d8, 0x40a3a28c59d5433b,
	0x40bd73d286bfe4d8, 0x40c268639437ef07, 0x40c88b2f704a9409, 0x40d268639437ef07, 0x40eb9c955e53e68b}

func TestTrigApple(t *testing.T) {
	t.Run("cos", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			stride uint32
		}{{name: "float32-stride-4093", stride: 4093}} {
			t.Run(tc.name, func(t *testing.T) { cosSweep(t, tc.stride) })
		}
	})
	t.Run("sincos", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			srs  []int
		}{{name: "rates", srs: []int{8000, 11025, 16000, 22050, 24000, 32000, 44100, 48000, 88200, 96000, 176400, 192000}}} {
			t.Run(tc.name, func(t *testing.T) {
				for _, sr := range tc.srs {
					for _, w := range waveformOmegas {
						x := float64(float64(1/float64(sr)) * f64(w))
						gs, gc := Sincos(x)
						ws, wc := applelibm.Sincos(x)
						if math.Float64bits(gs) != math.Float64bits(ws) || math.Float64bits(gc) != math.Float64bits(wc) {
							t.Errorf("sincos(%x) = %x %x, Apple %x %x", math.Float64bits(x), math.Float64bits(gs), math.Float64bits(gc), math.Float64bits(ws), math.Float64bits(wc))
						}
					}
				}
				for _, x := range []float64{-3, -0.5, 0.25, 0.9, 2, 3.5, 7, -100, 12345.678} {
					gs, gc := Sincos(x)
					ws, wc := applelibm.Sincos(x)
					if math.Float64bits(gs) != math.Float64bits(ws) || math.Float64bits(gc) != math.Float64bits(wc) {
						t.Errorf("sincos(%v) = %x %x, Apple %x %x", x, math.Float64bits(gs), math.Float64bits(gc), math.Float64bits(ws), math.Float64bits(wc))
					}
				}
			})
		}
	})
}

func TestTrigAppleSweep(t *testing.T) {
	if testing.Short() {
		t.Skip("cos on every 61st float32 input (every input with RB_EXHAUSTIVE)")
	}
	t.Run("cos", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			stride uint32
		}{{name: "float32", stride: 61}} {
			t.Run(tc.name, func(t *testing.T) {
				stride := tc.stride
				if os.Getenv("RB_EXHAUSTIVE") != "" {
					stride = 1
				}
				cosSweep(t, stride)
			})
		}
	})
}
