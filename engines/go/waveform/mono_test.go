package waveform_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

const EnvLibrary = "RB_LIBRARY_TSV"

func synth(sr, n int, stereo bool) waveform.Input {
	l, r := make([]float32, n), make([]float32, n)
	seed := uint32(1)
	beat := sr / 2
	for i := range n {
		seed = seed*1664525 + 1013904223
		noise := float32(int16(seed>>16)) / 4
		env := float32(beat-i%beat) / float32(beat)
		if (i/(sr*4))%3 == 2 {
			env = 0
		}
		l[i] = float32(int16(noise * env * env))
		r[i] = float32(int16(noise*env) / 2)
	}
	if !stereo {
		return waveform.Input{Channels: 1, L: l, R: l, SR: sr}
	}
	return waveform.Input{Channels: 2, L: l, R: r, SR: sr}
}

func TestMono(t *testing.T) {
	t.Run("synthetic", func(t *testing.T) {
		for _, tc := range []struct {
			n                int
			name             string
			pwav, pwv2, pwv3 string
			sr               int
			stereo           bool
		}{
			{n: 44100*20 + 123, name: "44100-stereo",
				pwav: "df7e98076ed18f754f78022470a1ba38e5da3ae2f7c938a421262216c16f1c98",
				pwv2: "717f369517a8d15ccf2eaf58850515541c13b2eef8c1ea801ad82bd8062b1bda",
				pwv3: "698f34c160d432d266b372a0c2139c5f3881075993a136a097a0ecc2ccdc1a77", sr: 44100, stereo: true},
			{n: 48000 * 20, name: "48000-mono",
				pwav: "dacc4b2af0d84f007151e2933b49cf16bee748116a9d4ef3a5f333a996594f7b",
				pwv2: "f4884a4477f28dc0f330b68a8069544a7dd975cd7e27f983fe15b2318767f921",
				pwv3: "c7b6ac36681975db76c0c27afca150507048cf3b295905661f261b0a44390b9b", sr: 48000},
		} {
			t.Run(tc.name, func(t *testing.T) {
				in := synth(tc.sr, tc.n, tc.stereo)
				p, ti, de, err := waveform.Mono(in)
				if err != nil {
					t.Fatal(err)
				}
				if len(p) != 400 || len(ti) != 100 || len(de) != (tc.n+tc.sr/150-1)/(tc.sr/150) {
					t.Fatalf("lengths %d, %d, %d", len(p), len(ti), len(de))
				}
				if got := [3]string{golden.Digest(p), golden.Digest(ti), golden.Digest(de)}; got != [3]string{tc.pwav, tc.pwv2, tc.pwv3} {
					t.Errorf("digests %q", got)
				}
			})
		}
	})
	t.Run("silence", func(t *testing.T) {
		in := waveform.Input{Channels: 2, L: make([]float32, 44100), R: make([]float32, 44100), SR: 44100}
		p, ti, de, err := waveform.Mono(in)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(p, bytes.Repeat([]byte{0xa2}, 400)) || !bytes.Equal(ti, bytes.Repeat([]byte{1}, 100)) ||
			!bytes.Equal(de, bytes.Repeat([]byte{0xe0}, 150)) {
			t.Errorf("PWAV %x, PWV2 %x, PWV3 %x", p, ti, de)
		}
	})
	t.Run("errors", func(t *testing.T) {
		for _, in := range []waveform.Input{
			{Channels: 2, L: make([]float32, 10), R: make([]float32, 10), SR: 96000},
			{Channels: 2, L: make([]float32, 10), R: make([]float32, 9), SR: 44100},
		} {
			if _, _, _, err := waveform.Mono(in); err == nil {
				t.Errorf("SR %d, %d/%d samples: no error", in.SR, len(in.L), len(in.R))
			}
		}
	})
}

func reference(t *testing.T) *rekordbox.Runtime {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("the rekordbox backend runs only on macOS arm64")
	}
	rt, err := rekordbox.Default(context.Background())
	if errors.Is(err, rekordbox.ErrVersion) || errors.Is(err, rekordbox.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Skipf("no rekordbox backend: %v", err)
	}
	return rt
}

var rekordboxSlots = make(chan struct{}, max(runtime.NumCPU()/2, 1))

func compare(t *testing.T, rt *rekordbox.Runtime, path string) {
	t.Helper()
	var want map[string][]byte
	var rerr error
	var wg sync.WaitGroup
	wg.Go(func() {
		rekordboxSlots <- struct{}{}
		defer func() { <-rekordboxSlots }()
		r, err := rt.Analyze(context.Background(), path, rekordbox.Options{NoCue: true, NoKey: true, NoPhrase: true})
		if err == nil {
			want = r.Waveform
		}
		rerr = err
	})
	d, err := pipeline.Decode(path, m4a.DefaultBackend())
	if err != nil {
		t.Fatal(err)
	}
	l, r := d.Fed()
	res := &waveform.Result{}
	res.Preview, res.Tiny, res.Detail, err = waveform.Mono(waveform.Input{Channels: d.Legacy.Channels, L: l, R: r, SR: d.Legacy.SR})
	if err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if rerr != nil {
		t.Fatal(rerr)
	}
	got := res.Tags()
	for _, tag := range []string{"PWAV", "PWV2", "PWV3"} {
		if g, w := got[tag], want[tag]; !bytes.Equal(g, w) {
			n, first := 0, -1
			for i := range min(len(g), len(w)) {
				if g[i] != w[i] {
					n++
					if first < 0 {
						first = i
					}
				}
			}
			t.Errorf("%s differs from rekordbox's: %d and %d bytes, %d differ, first at %d", tag, len(g), len(w), n, first)
		}
	}
}

func TestMonoWired(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes the 16 Wired CD tracks with rekordbox")
	}
	rt := reference(t)
	dir := fixture.Wired(t)
	t.Run("tracks", func(t *testing.T) {
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				g, _ := golden.WiredTrack(id)
				compare(t, rt, filepath.Join(dir, g.File))
			})
		}
	})
}

func libraryPaths(t *testing.T) map[string]string {
	t.Helper()
	name := os.Getenv(EnvLibrary)
	if name == "" {
		t.Skipf("%s unset (a TSV of rekordbox content id, ANLZ path, audio path)", EnvLibrary)
	}
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{}
	for line := range strings.Lines(string(b)) {
		if row := strings.Split(strings.TrimRight(line, "\n"), "\t"); len(row) >= 3 {
			paths[row[0]] = row[2]
		}
	}
	return paths
}

func TestMonoLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes library tracks with rekordbox")
	}
	paths := libraryPaths(t)
	rt := reference(t)
	t.Run("tracks", func(t *testing.T) {
		for _, id := range []string{
			"110633200", "131314975", "13556521", "190272684",
			"100383146", "108265769", "110014017", "115816730", "128881969", "15495181",
			"111553138", "125251247", "144020173", "157459178", "172106815", "186081479", "198235247", "213554476",
			"227413608", "244406608", "258689456", "30753848", "43193276", "55664039", "69186789",
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				path, ok := paths[id]
				if !ok {
					t.Skipf("%s has no row for %s", EnvLibrary, id)
				}
				compare(t, rt, path)
			})
		}
	})
}
