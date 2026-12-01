package backendtest_test

import (
	"context"
	"os"
	"runtime"
	"testing"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/backendtest"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
)

func TestConformance(t *testing.T) {
	t.Run("go", func(t *testing.T) {
		needAssets(t)
		backendtest.Run(t, pipeline.DefaultBackend())
	})
	t.Run("go-plugin", func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds and starts the go plugin")
		}
		needAssets(t)
		backendtest.Run(t, open(t, "go"))
	})
	t.Run("mixed", func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds and starts the go plugin")
		}
		needAssets(t)
		local := pipeline.DefaultBackend()
		backendtest.Wired(t, backend.Compose(open(t, "go"), map[backend.Stage]backend.Backend{backend.Beats: local, backend.Key: local,
			backend.Cues: local, backend.Loudness: local}, nil))
	})
	t.Run("rekordbox-plugin", func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds and starts the rekordbox plugin")
		}
		needRekordbox(t)
		backendtest.Run(t, open(t, "rekordbox"))
	})
}

func open(t *testing.T, name string) backend.Backend {
	t.Helper()
	backendtest.Plugins(t)
	path, err := plugin.Find(name)
	if err != nil {
		t.Fatal(err)
	}
	b, err := plugin.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b
}

func needAssets(t *testing.T) {
	t.Helper()
	if _, err := assets.Open(); err != nil {
		t.Skip(err)
	}
}

func needRekordbox(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("the rekordbox backend runs only on macOS arm64")
	}
	if _, err := os.Stat(rekordbox.DefaultApp); err != nil && os.Getenv(rekordbox.EnvApp) == "" {
		t.Skipf("no rekordbox install (set %s): %v", rekordbox.EnvApp, err)
	}
	if _, err := rekordbox.Default(context.Background()); errors.Is(err, rekordbox.ErrVersion) {
		t.Skip(err)
	} else if err != nil {
		t.Fatal(err)
	}
}
