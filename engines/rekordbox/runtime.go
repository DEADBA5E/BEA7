package rekordbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/cockroachdb/errors"
)

const (
	Driver          = "fullh"
	EnvApp          = "RB_APP"
	EnvCache        = "RB_RUNTIME_DIR"
	InstallName     = "@executable_path/librb.dylib"
	ResearchVersion = "7.2.20.0354"
	runtimeFormat   = "librb-2 clang -O1"
)

var VerifiedVersions = []string{"7.2.19.0342", ResearchVersion}

//go:embed csrc/*.c csrc/symbols.txt
var csrc embed.FS

type Config struct {
	App      string
	CacheDir string
}

type Runtime struct {
	App     string
	Dir     string
	Version string
}

func (rt *Runtime) Bin(name string) string { return filepath.Join(rt.Dir, "MacOS", name) }

func (rt *Runtime) Compile(ctx context.Context, out string, src fs.FS, files ...string) error {
	dir := filepath.Join(rt.Dir, "src", out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.Wrap(err, "rekordbox: compile")
	}
	args := []string{"-O1", "-o", rt.Bin(out)}
	for _, f := range files {
		b, err := fs.ReadFile(src, f)
		if err != nil {
			return errors.Wrapf(err, "rekordbox: compile %s", out)
		}
		p := filepath.Join(dir, filepath.Base(f))
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return errors.Wrapf(err, "rekordbox: compile %s", out)
		}
		args = append(args, p)
	}
	return run(ctx, "clang", args...)
}

func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return errors.Wrapf(err, "rekordbox: %s %s: %s", name, strings.Join(args, " "), tail(out))
	}
	return nil
}

func tail(b []byte) string {
	b = bytes.TrimSpace(b)
	if len(b) > 2000 {
		b = b[len(b)-2000:]
	}
	return string(b)
}

func sourceHash() string {
	h := sha256.New()
	h.Write([]byte(runtimeFormat))
	entries, _ := fs.ReadDir(csrc, "csrc")
	for _, e := range entries {
		b, _ := fs.ReadFile(csrc, "csrc/"+e.Name())
		h.Write([]byte("\x00" + e.Name() + "\x00" + strconv.Itoa(len(b)) + "\x00"))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func (c Config) withDefaults() (Config, error) {
	if c.App == "" {
		c.App = os.Getenv(EnvApp)
	}
	if c.App == "" {
		c.App = DefaultApp
	}
	if c.CacheDir == "" {
		c.CacheDir = os.Getenv(EnvCache)
	}
	if c.CacheDir == "" {
		d, err := os.UserCacheDir()
		if err != nil {
			return c, errors.Wrap(err, "rekordbox: no cache directory")
		}
		c.CacheDir = filepath.Join(d, "deadbea7")
	}
	abs, err := filepath.Abs(c.CacheDir)
	if err != nil {
		return c, errors.Wrap(err, "rekordbox: cache directory")
	}
	if strings.Contains(abs+"/", ".app/") {
		return c, errors.Newf("rekordbox: cache directory %s is inside an app bundle; macOS bundle protection stalls the driver there", abs)
	}
	c.CacheDir = abs
	return c, nil
}

var (
	runtimes   = map[Config]*Runtime{}
	runtimesMu sync.Mutex
)

func Default(ctx context.Context) (*Runtime, error) {
	c, err := Config{}.withDefaults()
	if err != nil {
		return nil, err
	}
	runtimesMu.Lock()
	defer runtimesMu.Unlock()
	if rt := runtimes[c]; rt != nil {
		return rt, nil
	}
	rt, err := Setup(ctx, c)
	if err != nil {
		return nil, err
	}
	runtimes[c] = rt
	return rt, nil
}

func Analyze(ctx context.Context, path string, o Options) (*Result, error) {
	rt, err := Default(ctx)
	if err != nil {
		return nil, err
	}
	return rt.Analyze(ctx, path, o)
}

func (rt *Runtime) Analyze(ctx context.Context, path string, o Options) (*Result, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.Wrap(err, "rekordbox")
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, errors.Wrap(err, "rekordbox")
	}
	if o.BPMRange < 0 || o.BPMRange > 10 {
		return nil, errors.Newf("rekordbox: BPM range index %d, want 0..10", o.BPMRange)
	}
	if o.BPMRange == 0 {
		o.BPMRange = 1
	}
	cmd := exec.CommandContext(ctx, rt.Bin(Driver), abs)
	cmd.Env = driverEnv(os.Environ(), rt.App, o)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, errors.Wrapf(err, "rekordbox: analyze %s: %s", path, tail(stderr.Bytes()))
	}
	r, err := ParseOutput(stdout.Bytes())
	if err != nil {
		return nil, errors.Wrapf(err, "rekordbox: analyze %s", path)
	}
	return r, nil
}

func driverEnv(env []string, app string, o Options) []string {
	out := make([]string, 0, len(env)+6)
	for _, e := range env {
		if !strings.HasPrefix(e, "FULLH_") && !strings.HasPrefix(e, "LIBRB=") {
			out = append(out, e)
		}
	}
	out = append(out,
		"FULLH_APP="+filepath.Join(app, "Contents"),
		"FULLH_PRIORKEY="+strconv.Itoa(o.PriorKey),
		"FULLH_RANGE="+strconv.Itoa(o.BPMRange))
	for _, f := range []struct {
		name string
		on   bool
	}{{"FULLH_NOCUE=1", o.NoCue}, {"FULLH_NOKEY=1", o.NoKey}, {"FULLH_NOPHRASE=1", o.NoPhrase}, {"FULLH_NOWAVE=1", o.NoWave}} {
		if f.on {
			out = append(out, f.name)
		}
	}
	return out
}
