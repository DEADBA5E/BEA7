//go:build cgo && (darwin || linux)

package m4a

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAfconvert(t *testing.T) {
	t.Run("roundtrip", func(t *testing.T) {
		if testing.Short() {
			t.Skip("encodes and decodes AAC files")
		}
		if _, err := exec.LookPath("afconvert"); err != nil {
			t.Skip("afconvert (macOS) not available")
		}
		dir := t.TempDir()
		wav := filepath.Join(dir, "tone.wav")
		writeTone(t, wav, 44100, 3*44100)
		for _, tc := range []struct {
			codec, kbps, name string
			ffmpeg            bool
			rate              int
		}{
			{codec: "aac", kbps: "128000", name: "lc-default", rate: 44100},
			{codec: "aach", kbps: "64000", name: "he-default", rate: 22050},
			{codec: "aac", ffmpeg: true, kbps: "128000", name: "lc-ffmpeg", rate: 44100},
			{codec: "aach", ffmpeg: true, kbps: "64000", name: "he-ffmpeg", rate: 22050},
		} {
			t.Run(tc.name, func(t *testing.T) {
				be := DefaultBackend()
				if tc.ffmpeg {
					if err := ffLoad("", ""); err != nil {
						t.Skip(err)
					}
					be = FFmpeg{}
				}
				out := filepath.Join(dir, tc.name+".m4a")
				if b, err := exec.Command("afconvert", "-f", "m4af", "-d", tc.codec, "-b", tc.kbps, wav, out).CombinedOutput(); err != nil {
					t.Fatalf("afconvert: %v %s", err, b)
				}
				d, err := DecodeFile(out, be)
				if err != nil {
					t.Fatal(err)
				}
				if d.Info.SampleRate != tc.rate || d.Info.Length != len(d.Info.Frames)*1024 || len(d.L) != d.Info.Length {
					t.Errorf("%v, %d samples", d.Info, len(d.L))
				}
				var e float64
				for _, v := range d.L {
					e += float64(v) * float64(v)
				}
				if e/float64(len(d.L)) < 1e-3 {
					t.Error("silent decode")
				}
			})
		}
	})
}

func writeTone(t *testing.T, path string, sr, n int) {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + 4*n))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(2))
	le(uint32(sr))
	le(uint32(sr * 4))
	le(uint16(4))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(4 * n))
	for i := range n {
		v := int16(12000 * math.Sin(2*math.Pi*440*float64(i)/float64(sr)))
		le(v)
		le(v)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
