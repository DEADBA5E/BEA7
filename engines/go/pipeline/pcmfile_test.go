package pipeline

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPCMFile(t *testing.T) {
	stereo := PCM{Channels: 2, L: []float32{0, -0.0, 1, float32(math.Inf(-1)), 0x1p-149}, R: []float32{3, 4, 5, 6, 7}, SR: 44100}
	mono := []float32{-32768, 32767, 0.5}
	t.Run("roundtrip", func(t *testing.T) {
		for _, tc := range []struct {
			d    *Decoded
			name string
		}{
			{&Decoded{Legacy: stereo, ML: stereo, ReaderSR: 44100}, "shared"},
			{&Decoded{Legacy: PCM{Channels: 2, L: stereo.L, R: stereo.R, SR: 44100}, ML: PCM{Channels: 2, L: stereo.R, R: stereo.L, SR: 44100},
				ReaderSR: 22050}, "two-readers"},
			{&Decoded{Legacy: PCM{Channels: 1, L: mono, R: mono, SR: 48000}, ML: PCM{Channels: 1, L: mono, R: mono, SR: 48000}, ReaderSR: 48000},
				"mono-same"},
			{&Decoded{Legacy: PCM{Channels: 1, L: mono, SR: 48000}, ML: PCM{Channels: 1, L: mono, SR: 48000}, ReaderSR: 48000}, "mono-left"},
			{&Decoded{Legacy: PCM{Channels: 2, L: []float32{}, R: []float32{}, SR: 44100}, ML: PCM{Channels: 2, L: []float32{}, R: []float32{},
				SR: 44100}, ReaderSR: 44100}, "empty"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "a.pcm")
				if err := WritePCM(path, tc.d); err != nil {
					t.Fatal(err)
				}
				got, err := ReadPCM(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range [][2]PCM{{got.Legacy, tc.d.Legacy}, {got.ML, tc.d.ML}} {
					if p[0].Channels != p[1].Channels || p[0].SR != p[1].SR || !reflect.DeepEqual(bits(p[0].L), bits(p[1].L)) ||
						!reflect.DeepEqual(bits(p[0].R), bits(p[1].R)) {
						t.Errorf("read %+v, wrote %+v", p[0], p[1])
					}
					if sameSlice(p[1].L, p[1].R) != sameSlice(p[0].L, p[0].R) {
						t.Error("right channel sharing not kept")
					}
				}
				if got.ReaderSR != tc.d.ReaderSR || sameStream(tc.d.Legacy, tc.d.ML) != sameStream(got.Legacy, got.ML) {
					t.Errorf("reader rate %d (want %d) or reader sharing differs", got.ReaderSR, tc.d.ReaderSR)
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		good := filepath.Join(t.TempDir(), "good.pcm")
		if err := WritePCM(good, &Decoded{Legacy: stereo, ML: stereo, ReaderSR: 44100}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(good)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			b    []byte
			name string
		}{
			{append([]byte("RIFF"), b[4:]...), "magic"},
			{b[:len(b)-1], "truncated"},
			{b[:10], "short"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "bad.pcm")
				if err := os.WriteFile(path, tc.b, 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err := ReadPCM(path); err == nil {
					t.Error("accepted")
				}
			})
		}
	})
}

func bits(a []float32) []uint32 {
	if a == nil {
		return nil
	}
	out := make([]uint32, len(a))
	for i, v := range a {
		out[i] = math.Float32bits(v)
	}
	return out
}
