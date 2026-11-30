package waveform_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
	"github.com/DEADBA5E/DEADBEA7/pipeline"
	"github.com/DEADBA5E/DEADBEA7/rekordbox"
	"github.com/DEADBA5E/DEADBEA7/waveform"
	"github.com/cockroachdb/errors"
)

const envLibrary = "RB_LIBRARY_TSV"

var colorTags = []string{"PWV4", "PWV5", "PWV6", "PWV7", "PWVC"}

func reference(t *testing.T) *rekordbox.Runtime {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("the rekordbox reference runs only on macOS arm64")
	}
	rt, err := rekordbox.Default(context.Background())
	if errors.Is(err, rekordbox.ErrVersion) {
		t.Skip(err)
	}
	if err != nil {
		t.Skipf("no rekordbox runtime: %v", err)
	}
	return rt
}

// ! The legacy reader's own rate (doc/spec/16-waveform-color.md §1): for HE-AAC whose nominal rate is
// ! 44.1/48 kHz the legacy feed is the half-rate AAC core, which the pipeline keeps unresampled.
func readerSR(d *pipeline.Decoded) int {
	if len(d.ML.L) != len(d.Legacy.L) && (d.Legacy.SR == 44100 || d.Legacy.SR == 48000) {
		return d.Legacy.SR / 2
	}
	return d.Legacy.SR
}

func colorOf(t *testing.T, in waveform.Input, sr int) map[string][]byte {
	t.Helper()
	var r waveform.Result
	if err := waveform.ColorAt(in, sr, &r); err != nil {
		t.Fatal(err)
	}
	return r.Tags()
}

func compareTags(t *testing.T, got, want map[string][]byte) {
	t.Helper()
	for _, name := range colorTags {
		if g, w := got[name], want[name]; !bytes.Equal(g, w) {
			i := 0
			for i < min(len(g), len(w)) && g[i] == w[i] {
				i++
			}
			t.Errorf("%s differs from rekordbox's at byte %d (%d vs %d bytes)", name, i, len(g), len(w))
		}
	}
}

func checkFile(t *testing.T, rt *rekordbox.Runtime, path string) {
	t.Helper()
	d, err := pipeline.Decode(path, m4a.DefaultBackend())
	if err != nil {
		t.Fatal(err)
	}
	L, R := d.Fed()
	got := colorOf(t, waveform.Input{Channels: d.Legacy.Channels, L: L, R: R, SR: d.Legacy.SR}, readerSR(d))
	ref, err := rt.Analyze(context.Background(), path, rekordbox.Options{NoCue: true, NoKey: true, NoPhrase: true})
	if err != nil {
		t.Fatal(err)
	}
	compareTags(t, got, ref.Waveform)
}

func TestColorWired(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes the 16 Wired CD tracks and runs rekordbox's analysis on each")
	}
	rt := reference(t)
	dir := fixture.Wired(t)
	t.Run("fullh", func(t *testing.T) {
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				g, _ := golden.WiredTrack(id)
				checkFile(t, rt, filepath.Join(dir, g.File))
			})
		}
	})
}

func libraryPaths(t *testing.T) map[string]string {
	t.Helper()
	p := os.Getenv(envLibrary)
	if p == "" {
		t.Skipf("%s not set (a TSV of rekordbox content id, ANLZ path, audio path)", envLibrary)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	paths := map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		if cols := strings.Split(s.Text(), "\t"); len(cols) == 3 {
			paths[cols[0]] = cols[2]
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestColorLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("decodes library tracks and runs rekordbox's analysis on each")
	}
	rt := reference(t)
	paths := libraryPaths(t)
	t.Run("fullh", func(t *testing.T) {
		for _, id := range []string{
			"100177435", "121689715", "148849946", "172479954", "195954557", "220004449", "245087802", "28723472",
			"48709768", "71471744", "94653800",
			"100383146", "108265769", "115816730", "128881969", "163905681", "180979083",
			"110633200", "131314975", "13556521", "190272684", "206113548", "26563228", "86193295",
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				path, ok := paths[id]
				if !ok {
					t.Skipf("%s is not in %s", id, os.Getenv(envLibrary))
				}
				if _, err := os.Stat(path); err != nil {
					t.Skip(err)
				}
				checkFile(t, rt, path)
			})
		}
	})
}

func synthetic(sr, seconds int) []float32 {
	x := make([]float32, sr*seconds)
	for i := range x {
		ts := float64(i) / float64(sr)
		if ts >= 3 && ts < 7 {
			continue
		}
		v := 8000 * math.Sin(2*math.Pi*110*ts)
		if int(ts*4)%2 == 1 {
			v += 3000 * math.Sin(2*math.Pi*2500*ts)
		}
		v += 1500 * math.Sin(2*math.Pi*7000*ts)
		x[i] = float32(max(-32768, min(32767, int(v))))
	}
	return x
}

func writeWAV(t *testing.T, path string, x []float32, sr int) {
	t.Helper()
	var b bytes.Buffer
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + 2*len(x)))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(sr), uint32(2 * sr), uint16(2), uint16(16)} {
		le(v)
	}
	b.WriteString("data")
	le(uint32(2 * len(x)))
	for _, v := range x {
		le(int16(v))
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func digest(tags map[string][]byte) string {
	h := sha256.New()
	for _, name := range colorTags {
		h.Write(tags[name])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ! A 10 s mono tone mix with 4 s of digital silence, 48 kHz and 44.1 kHz. The recorded digests are the
// ! outputs that the fullh subtest checks against rekordbox's own WaveCreator (on a WAV of the same samples).
func TestColorSynthetic(t *testing.T) {
	t.Run("digest", func(t *testing.T) {
		for _, tc := range []struct {
			digest string
			name   string
			sr     int
		}{
			{digest: "94821a8921c30cf86110e3a7d67a5ad65b9493b740dddc682ae0484115b7ac9b", name: "48000", sr: 48000},
			{digest: "c2c3dcf3ff25263996a279453a506d6f63701f382e649308e08aa2e2775374ad", name: "44100", sr: 44100},
		} {
			t.Run(tc.name, func(t *testing.T) {
				x := synthetic(tc.sr, 10)
				got := colorOf(t, waveform.Input{Channels: 1, L: x[:len(x)-1], SR: tc.sr}, tc.sr)
				if d := digest(got); d != tc.digest {
					t.Errorf("digest %s, want %s", d, tc.digest)
				}
			})
		}
	})
	t.Run("fullh", func(t *testing.T) {
		if testing.Short() {
			t.Skip("runs rekordbox's analysis on the synthetic WAVs")
		}
		rt := reference(t)
		for _, tc := range []struct {
			name string
			sr   int
		}{{name: "48000", sr: 48000}, {name: "44100", sr: 44100}} {
			t.Run(tc.name, func(t *testing.T) {
				x := synthetic(tc.sr, 10)
				path := filepath.Join(t.TempDir(), "synthetic.wav")
				writeWAV(t, path, x, tc.sr)
				ref, err := rt.Analyze(context.Background(), path, rekordbox.Options{NoCue: true, NoKey: true, NoPhrase: true})
				if err != nil {
					t.Fatal(err)
				}
				compareTags(t, colorOf(t, waveform.Input{Channels: 1, L: x[:len(x)-1], SR: tc.sr}, tc.sr), ref.Waveform)
			})
		}
	})
}

func BenchmarkColor(b *testing.B) {
	x := synthetic(44100, 300)
	in := waveform.Input{Channels: 1, L: x[:len(x)-1], SR: 44100}
	for b.Loop() {
		var r waveform.Result
		if err := waveform.ColorAt(in, 44100, &r); err != nil {
			b.Fatal(err)
		}
	}
}
