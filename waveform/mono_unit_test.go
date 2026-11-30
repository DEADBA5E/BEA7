package waveform

import (
	"math"
	"testing"
)

func TestMonoParts(t *testing.T) {
	t.Run("filters", func(t *testing.T) {
		for _, tc := range []struct {
			got  iirStage
			name string
			want [5]uint64
		}{
			{highPass(283, 44100, qButter), "hp283-44100",
				[5]uint64{0x3fef19bc37e7b5da, 0xbfff19bc37e7b5da, 0x3fef19bc37e7b5da, 0xbfff167f968afb85, 0x3fee39f1b288e062}},
			{highPass(7900, 44100, qButter), "hp7900-44100",
				[5]uint64{0x3fdbf25d1a7f12d3, 0xbfebf25d1a7f12d3, 0x3fdbf25d1a7f12d3, 0xbfe0d352b865dc83, 0x3fcc459df2612494}},
			{highPass(7900, 48000, qButter), "hp7900-48000",
				[5]uint64{0x3fde14cc68cc9f8e, 0xbfee14cc68cc9f8e, 0x3fde14cc68cc9f8e, 0xbfe45a9746a31c62, 0x3fcf3c062bd88ae5}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				q := tc.got
				got := [5]uint64{math.Float64bits(q.b0), math.Float64bits(q.b1), math.Float64bits(q.b2), math.Float64bits(q.a1), math.Float64bits(q.a2)}
				if got != tc.want {
					t.Errorf("coefficients %#x, want %#x (doc/spec/05-ba2-frontend.md §5.3)", got, tc.want)
				}
			})
		}
	})
	t.Run("tan", func(t *testing.T) {
		for _, sr := range []int{44100, 48000} {
			want := math.Tan(math.Float64frombits(0x407d73d286bfe4d8) / float64(sr))
			if d := int64(zoomTan[sr]) - int64(math.Float64bits(want)); d < -1 || d > 1 {
				t.Errorf("%d Hz: tan %#x, math.Tan %#x", sr, zoomTan[sr], math.Float64bits(want))
			}
		}
	})
	t.Run("vdevide", func(t *testing.T) {
		for _, tc := range []struct {
			h    float32
			want uint8
		}{{-1, 2}, {0, 2}, {1, 2}, {2195.4558, 2}, {2195.456, 3}, {50790.4, 25}, {1e9, 25}, {4096, 5}} {
			if got := vDivide(tc.h); got != tc.want {
				t.Errorf("V_Devide(%v) = %d, want %d", tc.h, got, tc.want)
			}
		}
	})
	t.Run("dots", func(t *testing.T) {
		for _, tc := range []struct {
			h    float32
			want uint8
		}{{0, 1}, {0.9, 1}, {1, 2}, {0x517, 2}, {0x518, 3}, {0x50c2, 14}, {0x50c3, 15}} {
			if got := dotsLevel(tc.h); got != tc.want {
				t.Errorf("dots level of %v = %d, want %d", tc.h, got, tc.want)
			}
		}
	})
	t.Run("color", func(t *testing.T) {
		for _, tc := range []struct {
			b    bandDB
			want uint8
		}{
			{bandDB{hi: 0, lo: 13, mid: 3}, 5},
			{bandDB{hi: 0, lo: 13, mid: 4}, 4},
			{bandDB{hi: 20, lo: 25, mid: 10}, 2},
			{bandDB{hi: 25, lo: 25, mid: 10}, 3},
			{bandDB{hi: 10, lo: 25, mid: 20}, 0},
			{bandDB{hi: 10, lo: 20, mid: 20}, 1},
		} {
			if got := tc.b.color(); got != tc.want {
				t.Errorf("colour of %+v = %d, want %d", tc.b, got, tc.want)
			}
		}
	})
	t.Run("normalize", func(t *testing.T) {
		z := &zoomMaker{entries: make([]zoomEntry, 8), peak: 23405}
		z.entries[0].height, z.entries[7].height = 20855, 20855
		z.normalize()
		if a, b := z.entries[0].height, z.entries[7].height; a != 24 || b != 25 {
			t.Errorf("heights %d (NEON lane) and %d (scalar tail), want 24 and 25", a, b)
		}
	})
	t.Run("sum", func(t *testing.T) {
		x := make([]float32, 16)
		for i := range x {
			x[i] = -1
		}
		if got := sumAbs(x, 1<<24); got != 1<<24+12 {
			t.Errorf("sum %v, want 2^24 + 12 (lane order; a sequential sum gives 2^24)", got)
		}
	})
}
