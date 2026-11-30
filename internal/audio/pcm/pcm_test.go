package pcm

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func stageFile(t *testing.T, set, id, name string) []byte {
	t.Helper()
	root := os.Getenv("RB_STAGES")
	if root == "" {
		_, file, _, _ := runtime.Caller(0)
		root = filepath.Join(filepath.Dir(file), "..", "..", "..", ".cache", "stages")
	}
	b, err := os.ReadFile(filepath.Join(root, set, id, name))
	if err != nil {
		t.Skipf("no stage dump (set RB_STAGES): %v", err)
	}
	return b
}

func TestSample(t *testing.T) {
	t.Run("values", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			want int16
			x    uint32
		}{
			{name: "zero", want: 0, x: 0x00000000},
			{name: "one", want: 32767, x: 0x3f800000},
			{name: "minus-one", want: -32768, x: 0xbf800000},
			{name: "half", want: 16384, x: 0x3f000000},
			{name: "lsb", want: 1, x: 0x38000000},
			{name: "minus-lsb", want: -1, x: 0xb8000000},
			{name: "half-lsb", want: 0, x: 0x37800000},
			{name: "minus-1.5-lsb", want: -1, x: 0xb8400000},
			{name: "truncate", want: -32767, x: 0xbf7fff58},
			{name: "clip", want: 32767, x: 0x3fc00000},
			{name: "minus-clip", want: -32768, x: 0xbfc00000},
			{name: "inf", want: 32767, x: 0x7f800000},
			{name: "minus-inf", want: -32768, x: 0xff800000},
			{name: "nan", want: -32768, x: 0x7fc00000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := Sample(math.Float32frombits(tc.x)); got != tc.want {
					t.Errorf("Sample(%v) = %d, want %d", math.Float32frombits(tc.x), got, tc.want)
				}
			})
		}
	})
	t.Run("recorded", func(t *testing.T) {
		for _, id := range []string{"scale"} {
			t.Run(id, func(t *testing.T) {
				in, out := stageFile(t, "synth", id, "scale_in.f32"), stageFile(t, "synth", id, "scale_out.i16")
				for i := range len(in) / 4 {
					x := math.Float32frombits(binary.LittleEndian.Uint32(in[4*i:]))
					want := int16(binary.LittleEndian.Uint16(out[2*i:]))
					if got := Sample(x); got != want {
						t.Fatalf("Sample(%v) = %d, want %d", x, got, want)
					}
				}
			})
		}
	})
}

func TestFromFloat(t *testing.T) {
	t.Run("layout", func(t *testing.T) {
		L, R := []float32{0.5, -1, 2}, []float32{0.25, 1, float32(math.NaN())}
		for _, tc := range []struct {
			channels int
			name     string
			want     []int16
		}{
			{channels: 1, name: "mono", want: []int16{16384, -32768, 32767}},
			{channels: 2, name: "stereo", want: []int16{16384, 8192, -32768, 32767, 32767, -32768}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p := FromFloat(L, R, tc.channels, 44100)
				if !slices.Equal(p.Data, tc.want) || p.Length != 3 || p.SR != 44100 || p.Channels != tc.channels {
					t.Errorf("got %+v, want data %v", *p, tc.want)
				}
			})
		}
	})
}

func TestDecodeFile(t *testing.T) {
	t.Run("errors", func(t *testing.T) {
		for _, tc := range []struct{ name, path string }{
			{name: "extension", path: "track.wav"},
			{name: "missing-mp3", path: "missing.mp3"},
			{name: "missing-flac", path: "missing.flac"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := DecodeFile(filepath.Join(t.TempDir(), tc.path)); err == nil {
					t.Error("no error")
				}
			})
		}
	})
}
