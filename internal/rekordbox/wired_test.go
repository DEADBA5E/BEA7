package rekordbox

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
	"github.com/cockroachdb/errors"
)

func testRuntime(t *testing.T) *Runtime {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("the rekordbox backend runs only on macOS arm64")
	}
	c, err := Config{}.withDefaults()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.App, "Contents", "MacOS", "rekordbox")); err != nil {
		t.Skipf("no rekordbox install (set RB_APP): %v", err)
	}
	rt, err := Default(context.Background())
	if errors.Is(err, ErrVersion) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("runs rekordbox's analysis on a whole track")
	}
	rt := testRuntime(t)
	g, _ := golden.WiredTrack("230060979")
	path := fixture.WiredPath(t, g)
	t.Run("options", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			o    Options
		}{
			{"all", Options{}},
			{"beats-only", Options{NoCue: true, NoKey: true, NoPhrase: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r, err := rt.Analyze(context.Background(), path, tc.o)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("load %.1fs, decode %.2fs, feed %.2fs, beat %.2fs, key %.2fs, phrase %.2fs, cue %.2fs",
					r.Timings.Load.Seconds(), r.Timings.Decode.Seconds(), r.Timings.Feed.Seconds(), r.Timings.Beat.Seconds(),
					r.Timings.Key.Seconds(), r.Timings.Phrase.Seconds(), r.Timings.Cue.Seconds())
				if r.BPM != g.BPM || !bytes.Equal(r.PQTZ(), g.Tag("PQTZ")) {
					t.Errorf("BPM %d or the beat grid differs from rekordbox %s's", r.BPM, golden.RekordboxVersion)
				}
				if tc.o.NoKey {
					if r.Key != -1 || r.PSSI != nil || len(r.Cues) != 0 {
						t.Errorf("key %d, PSSI %d bytes, %d cues; want none", r.Key, len(r.PSSI), len(r.Cues))
					}
					return
				}
				if r.KeyName != g.Key || !bytes.Equal(golden.MaskPSSI(r.PSSI), golden.MaskPSSI(g.Tag("PSSI"))) || len(r.Cues) != len(g.Cues) {
					t.Errorf("key %s, PSSI %d bytes, %d cues; want %s, %d, %d", r.KeyName, len(r.PSSI), len(r.Cues), g.Key, len(g.Tag("PSSI")), len(g.Cues))
				}
				for i := range min(len(r.Cues), len(g.Cues)) {
					if golden.Cue(r.Cues[i]) != g.Cues[i] {
						t.Errorf("cue %d: %+v, want %+v", i, r.Cues[i], g.Cues[i])
					}
				}
			})
		}
	})
}
