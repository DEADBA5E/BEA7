package backendtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/cockroachdb/errors"
)

var (
	pluginDir  string
	pluginErr  error
	pluginOnce sync.Once
)

// ! Plugins builds the deadbea7-backend-* executables of this checkout once per test binary and
// ! puts them first on the plugin search path, so the tests run the plugins of the code under test.
// ! Test binaries run in parallel, so each builds into its own directory and renames the
// ! executables into place: a plugin another package is running keeps its file.
func Plugins(t testing.TB) string {
	t.Helper()
	pluginOnce.Do(func() { pluginDir, pluginErr = buildPlugins() })
	if pluginErr != nil {
		t.Fatal(pluginErr)
	}
	t.Setenv(plugin.EnvPath, pluginDir)
	return pluginDir
}

func buildPlugins() (string, error) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	dir := fixture.Cache("plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	cmd := exec.Command("go", "build", "-o", tmp+string(filepath.Separator), "./cmd/deadbea7-backend-go", "./cmd/deadbea7-backend-ml", "./cmd/deadbea7-backend-rekordbox")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", errors.Newf("build the backend plugins: %v: %s", err, out)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(tmp, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return "", err
		}
	}
	return dir, nil
}
