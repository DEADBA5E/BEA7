package backendtest

import (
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
func Plugins(t testing.TB) string {
	t.Helper()
	pluginOnce.Do(func() {
		_, file, _, _ := runtime.Caller(0)
		root := filepath.Join(filepath.Dir(file), "..", "..")
		pluginDir = fixture.Cache("plugins")
		cmd := exec.Command("go", "build", "-o", pluginDir+string(filepath.Separator), "./cmd/deadbea7-backend-go", "./cmd/deadbea7-backend-rekordbox")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			pluginErr = errors.Newf("build the backend plugins: %v: %s", err, out)
		}
	})
	if pluginErr != nil {
		t.Fatal(pluginErr)
	}
	t.Setenv(plugin.EnvPath, pluginDir)
	return pluginDir
}
