package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	cdb "github.com/DEADBA5E/CDB/v2"

	"github.com/DEADBA5E/DEADBEA7/assets"
)

func TestMain(m *testing.M) {
	weights = func() error { return nil }
	os.Exit(m.Run())
}

func TestWithoutBeats(t *testing.T) {
	t.Run("usage", func(t *testing.T) {
		for _, tc := range []struct {
			args []string
			want string
		}{
			{args: []string{"analyze", "-without-beats", "-engine", "rekordbox"}, want: "-without-beats takes only the go engine"},
			{args: []string{"analyze", "-fill", "-force"}, want: "-fill and -without-beats never do"},
			{args: []string{"analyze", "-without-beats", "-force"}, want: "-fill and -without-beats never do"},
		} {
			if code, _, stderr := run(t, tc.args...); code != 2 || !strings.Contains(stderr, tc.want) {
				t.Errorf("%v: exit %d, stderr %q, want %q", tc.args, code, stderr, tc.want)
			}
		}
	})
	weights = func() error { return assets.ErrNoAssets }
	t.Cleanup(func() { weights = func() error { return nil } })
	root := music(t)
	t.Run("no-weights", func(t *testing.T) {
		code, out, stderr := run(t, "analyze", root)
		if code != 0 || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "no rekordbox model weights") || !strings.Contains(out, "go: 2 analyzed, 0 failed, 0 up to date") {
			t.Errorf("exit %d, stdout %q, stderr %q, want both tracks analyzed and the weights missing said once", code, out, stderr)
		}
		db, err := cdb.OpenReadOnly(t.Context(), filepath.Join(root, "main.cdb"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var analyses, grids, waves int
		if err := db.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM analyses WHERE selected=1), (SELECT count(*) FROM beats), (SELECT count(*) FROM waveforms)").Scan(&analyses, &grids, &waves); err != nil {
			t.Fatal(err)
		}
		if analyses != 2 || grids != 0 || waves != 14 {
			t.Errorf("%d current analyses, %d grids, %d waveforms; want 2, 0, 14", analyses, grids, waves)
		}
	})
	t.Run("again", func(t *testing.T) {
		if code, out, _ := run(t, "analyze", root); code != 0 || !strings.Contains(out, "go: 0 analyzed, 0 failed, 2 up to date") {
			t.Errorf("exit %d, stdout %q, want nothing to do", code, out)
		}
	})
	t.Run("force", func(t *testing.T) {
		if code, _, stderr := run(t, "analyze", "-force", root); code != 1 || !strings.Contains(stderr, "-force replaces analyses, which needs") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
	})
}
