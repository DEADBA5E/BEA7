package research

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
	"github.com/cockroachdb/errors"
)

func TestBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the rekordbox runtime and compiles every research driver")
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("the rekordbox runtime is macOS arm64 only")
	}
	app := os.Getenv(rekordbox.EnvApp)
	if app == "" {
		app = rekordbox.DefaultApp
	}
	if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "rekordbox")); err != nil {
		t.Skipf("no rekordbox install (set RB_APP): %v", err)
	}
	rt, err := rekordbox.Default(context.Background())
	if errors.Is(err, rekordbox.ErrVersion) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	bins, err := Build(context.Background(), rt)
	if errors.Is(err, rekordbox.ErrVersion) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Run("load", func(t *testing.T) {
		for _, tc := range []struct{ name string }{{"ba2h"}} {
			t.Run(tc.name, func(t *testing.T) {
				if out, err := exec.Command(rt.Bin(tc.name)).CombinedOutput(); err != nil {
					t.Errorf("%s does not load librb: %v: %s", tc.name, err, out)
				}
			})
		}
	})
	if len(bins) != len(Tools) {
		t.Errorf("built %d tools, want %d", len(bins), len(Tools))
	}
}
