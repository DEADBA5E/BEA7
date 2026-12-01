package loudness_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

type synth struct {
	channels int
	name     string
	seconds  int
	shape    func(i, sr, ch int, noise int32) int32
	sr       int
}

func (s synth) pcm() (L, R []float32) {
	n := s.seconds * s.sr
	L = make([]float32, n)
	R = make([]float32, n)
	x := uint32(0x9e3779b9)
	for i := range n {
		for c, out := range [2][]float32{L, R} {
			x ^= x << 13
			x ^= x >> 17
			x ^= x << 5
			v := s.shape(i, s.sr, c, int32(x>>16)-32768)
			out[i] = float32(min(max(v, -32768), 32767))
		}
	}
	if s.channels == 1 {
		copy(R, L)
	}
	return L, R
}

func pulse(i, sr int, noise int32) int32 {
	p := i % (sr / 2)
	return int32(int64(noise) * int64(max(sr/8-p, 0)) / int64(sr/8))
}

func level(sec int) int32 {
	switch {
	case sec < 8:
		return 1 << 10
	case sec < 12:
		return 0
	case sec < 30:
		return 1 << 13
	case sec < 31:
		return 1 << 16
	case sec < 50:
		return 3 << 8
	default:
		return 5 << 11
	}
}

// ! Beat-pulsed noise (fullh needs a beat grid to report loudness), written by TestDumpSynth,
// ! encoded with flac and measured by fullh (TestAnalyze holds fullh's values).
var synths = []synth{
	{channels: 2, name: "stereo-44100", seconds: 73, shape: func(i, sr, ch int, noise int32) int32 {
		return pulse(i, sr, noise) * level(i/sr+3*ch) >> 14
	}, sr: 44100},
	{channels: 1, name: "mono-48000", seconds: 40, shape: func(i, sr, ch int, noise int32) int32 {
		return pulse(i, sr, noise) * level(2*i/sr) >> 14
	}, sr: 48000},
	{channels: 2, name: "loud-48000", seconds: 35, shape: func(i, sr, ch int, noise int32) int32 {
		return pulse(i, sr, noise)*3 + noise>>(4+ch)
	}, sr: 48000},
	{channels: 2, name: "quiet-44100", seconds: 20, shape: func(i, sr, ch int, noise int32) int32 { return pulse(i, sr, noise) >> 8 }, sr: 44100},
}

func synthNamed(t *testing.T, name string) synth {
	t.Helper()
	for _, s := range synths {
		if s.name == name {
			return s
		}
	}
	t.Fatalf("no synthetic signal %q", name)
	return synth{}
}

func TestDumpSynth(t *testing.T) {
	t.Run("dump", func(t *testing.T) {
		dir := os.Getenv("RB_DUMP")
		if dir == "" {
			t.Skip("set RB_DUMP=<dir> to write the synthetic signals as raw s16le for flac")
		}
		for _, s := range synths {
			L, R := s.pcm()
			L, R = append(L, 0), append(R, 0)
			var b []byte
			for i := range L {
				b = binary.LittleEndian.AppendUint16(b, uint16(int16(L[i])))
				if s.channels == 2 {
					b = binary.LittleEndian.AppendUint16(b, uint16(int16(R[i])))
				}
			}
			if err := os.WriteFile(filepath.Join(dir, s.name+".raw"), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	})
}
