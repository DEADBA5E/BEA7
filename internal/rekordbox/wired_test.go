package rekordbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/cockroachdb/errors"
)

type wiredGolden struct {
	BPM  int32    `json:"bpm"`
	Cues [][5]int `json:"cues"`
	File string   `json:"file"`
	Key  string   `json:"key"`
	PQTZ string   `json:"pqtz"`
	PSSI string   `json:"pssi"`
}

func wiredDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("RB_WIRED")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Downloads", "The_WIRED_CD_Rip_Sample_Mash_Share-2769")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("Wired CD audio not found (set RB_WIRED): %v", err)
	}
	return dir
}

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

func masked(b []byte) []byte {
	b = bytes.Clone(b)
	if len(b) > 0x1d {
		b[0x1d] = 0
	}
	return b
}

func checkWired(t *testing.T, rt *Runtime, path string, g wiredGolden) {
	t0 := time.Now()
	r, err := rt.Analyze(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%.1fs (load %.1fs, decode %.2fs, feed %.2fs, beat %.2fs, key %.2fs, phrase %.2fs, cue %.2fs)",
		time.Since(t0).Seconds(), r.Timings.Load.Seconds(), r.Timings.Decode.Seconds(), r.Timings.Feed.Seconds(),
		r.Timings.Beat.Seconds(), r.Timings.Key.Seconds(), r.Timings.Phrase.Seconds(), r.Timings.Cue.Seconds())
	if r.BPM != g.BPM {
		t.Errorf("BPM %d, want %d", r.BPM, g.BPM)
	}
	if d := sha256.Sum256(r.PQTZ()); hex.EncodeToString(d[:]) != g.PQTZ {
		t.Errorf("PQTZ differs from ANLZ0000.DAT (%d beats)", len(r.Beats))
	}
	if r.KeyName != g.Key {
		t.Errorf("key %s, want %s", r.KeyName, g.Key)
	}
	if want, _ := hex.DecodeString(g.PSSI); !bytes.Equal(masked(r.PSSI), masked(want)) {
		t.Errorf("PSSI differs from ANLZ0000.EXT (%d vs %d bytes)", len(r.PSSI), len(want))
	}
	got := make([][5]int, len(r.Cues))
	for i, c := range r.Cues {
		got[i] = [5]int{c.Kind, c.InMsec, c.InFrame, c.InMpegFrame, c.InMpegAbs}
	}
	if !slices.Equal(got, g.Cues) {
		t.Errorf("cues %v, want %v", got, g.Cues)
	}
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("runs rekordbox's analysis on 16 tracks")
	}
	dir := wiredDir(t)
	rt := testRuntime(t)
	b, err := os.ReadFile("testdata/wired.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]wiredGolden
	if err := json.Unmarshal(b, &golden); err != nil {
		t.Fatal(err)
	}
	t.Run("track", func(t *testing.T) {
		for _, tc := range []struct {
			key  string
			name string
		}{
			{"", "110014017"}, {"", "15495181"}, {"", "17765000"}, {"", "186220684"}, {"", "209453219"}, {"", "230060979"},
			{"Dm", "241389004"}, {"", "258455905"}, {"", "2905472"}, {"", "3151758"}, {"", "64852368"}, {"", "69443345"},
			{"", "72790926"}, {"", "75837571"}, {"", "76160460"}, {"", "79570927"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				g, ok := golden[tc.name]
				if !ok {
					t.Fatal("no golden")
				}
				if tc.key != "" {
					g.Key = tc.key
				}
				checkWired(t, rt, filepath.Join(dir, g.File), g)
			})
		}
	})
	t.Run("options", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			o    Options
		}{
			{"230060979", Options{NoCue: true, NoKey: true, NoPhrase: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				g := golden[tc.name]
				r, err := rt.Analyze(context.Background(), filepath.Join(dir, g.File), tc.o)
				if err != nil {
					t.Fatal(err)
				}
				if d := sha256.Sum256(r.PQTZ()); hex.EncodeToString(d[:]) != g.PQTZ || r.BPM != g.BPM {
					t.Errorf("beat grid differs with the other stages off (BPM %d)", r.BPM)
				}
				if r.Key != -1 || r.PSSI != nil || len(r.Cues) != 0 {
					t.Errorf("key %d, PSSI %d bytes, %d cues; want none", r.Key, len(r.PSSI), len(r.Cues))
				}
			})
		}
	})
}
