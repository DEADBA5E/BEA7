package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cockroachdb/errors"
)

const (
	EnvPath = "DEADBEA7_PLUGIN_PATH"
	Prefix  = "deadbea7-backend-"
)

var ErrNotFound = errors.New("plugin: no such backend")

func dirs() []string {
	ds := filepath.SplitList(os.Getenv(EnvPath))
	if exe, err := os.Executable(); err == nil {
		ds = append(ds, filepath.Dir(exe))
	}
	return append(ds, filepath.SplitList(os.Getenv("PATH"))...)
}

func Find(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return "", errors.Mark(errors.Newf("plugin: %q is not a backend name", name), ErrNotFound)
	}
	for _, d := range dirs() {
		if d == "" {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(d, Prefix+name)); err == nil {
			return filepath.Abs(p)
		}
	}
	return "", errors.Mark(errors.Newf("plugin: no backend %q: no %s%s in $%s, next to this program or on $PATH", name, Prefix, name, EnvPath),
		ErrNotFound)
}

func List() map[string]string {
	found := map[string]string{}
	for _, d := range dirs() {
		entries, err := os.ReadDir(d)
		if d == "" || err != nil {
			continue
		}
		for _, e := range entries {
			name, ok := strings.CutPrefix(strings.TrimSuffix(e.Name(), ".exe"), Prefix)
			if !ok || name == "" {
				continue
			}
			if _, seen := found[name]; seen {
				continue
			}
			if p, err := exec.LookPath(filepath.Join(d, e.Name())); err == nil {
				found[name], _ = filepath.Abs(p)
			}
		}
	}
	return found
}
