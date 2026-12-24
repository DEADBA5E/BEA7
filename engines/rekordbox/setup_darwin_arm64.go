package rekordbox

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cockroachdb/errors"
)

type stamp struct {
	Binary  string `json:"binary"`
	Hash    string `json:"hash"`
	ModTime int64  `json:"mod_time"`
	Size    int64  `json:"size"`
	Version string `json:"version"`
}

func Setup(ctx context.Context, c Config) (*Runtime, error) {
	c, err := c.withDefaults()
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(c.App, "Contents", "MacOS", "rekordbox")
	fi, err := os.Stat(bin)
	if err != nil {
		return nil, errors.Wrap(err, "rekordbox: no rekordbox install")
	}
	version, err := appVersion(ctx, c.App)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(VerifiedVersions, version) {
		return nil, errors.Mark(errors.Newf("rekordbox: %s is version %s; the driver is verified for %s only", c.App, version, strings.Join(VerifiedVersions, " and ")), ErrVersion)
	}
	hash := sourceHash()
	want := stamp{Binary: bin, Hash: hash, ModTime: fi.ModTime().UnixNano(), Size: fi.Size(), Version: version}
	rt := &Runtime{App: c.App, Dir: filepath.Join(c.CacheDir, "rekordbox-"+version+"-"+hash), Version: version}
	if readStamp(rt.Dir) == want {
		return rt, nil
	}
	if err := os.MkdirAll(c.CacheDir, 0o755); err != nil {
		return nil, errors.Wrap(err, "rekordbox: runtime cache")
	}
	tmp, err := os.MkdirTemp(c.CacheDir, ".build-*")
	if err != nil {
		return nil, errors.Wrap(err, "rekordbox: runtime cache")
	}
	defer os.RemoveAll(tmp)
	if err := build(ctx, &Runtime{App: c.App, Dir: tmp, Version: version}, bin, want); err != nil {
		return nil, err
	}
	if readStamp(rt.Dir) != want {
		_ = os.RemoveAll(rt.Dir)
	}
	if err := os.Rename(tmp, rt.Dir); err != nil && readStamp(rt.Dir) != want {
		return nil, errors.Wrap(err, "rekordbox: install runtime")
	}
	return rt, nil
}

func appVersion(ctx context.Context, app string) (string, error) {
	out, err := exec.CommandContext(ctx, "plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-",
		filepath.Join(app, "Contents", "Info.plist")).Output()
	if err != nil {
		return "", errors.Wrapf(err, "rekordbox: read the version of %s", app)
	}
	return strings.TrimSpace(string(out)), nil
}

func readStamp(dir string) stamp {
	var s stamp
	if b, err := os.ReadFile(filepath.Join(dir, "stamp.json")); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func build(ctx context.Context, rt *Runtime, bin string, st stamp) error {
	contents := filepath.Join(rt.App, "Contents")
	macos := filepath.Join(rt.Dir, "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		return errors.Wrap(err, "rekordbox: runtime")
	}
	if err := clone(ctx, filepath.Join(contents, "Frameworks"), rt.Dir); err != nil {
		return err
	}
	libs, err := filepath.Glob(filepath.Join(contents, "MacOS", "*.dylib"))
	if err != nil {
		return errors.Wrap(err, "rekordbox: runtime")
	}
	for _, l := range libs {
		if err := clone(ctx, l, macos); err != nil {
			return err
		}
	}
	if err := writeDylib(bin, filepath.Join(macos, "librb.dylib")); err != nil {
		return err
	}
	if err := run(ctx, "codesign", "-f", "-s", "-", filepath.Join(macos, "librb.dylib")); err != nil {
		return err
	}
	if err := writeSymbols(rt, filepath.Join(macos, "librb.dylib")); err != nil {
		return err
	}
	if err := rt.Compile(ctx, Driver, csrc, "csrc/"+Driver+".c"); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", " ")
	if err != nil {
		return errors.Wrap(err, "rekordbox: runtime stamp")
	}
	return errors.Wrap(os.WriteFile(filepath.Join(rt.Dir, "stamp.json"), b, 0o644), "rekordbox: runtime stamp")
}

func clone(ctx context.Context, src, dstDir string) error {
	if err := run(ctx, "cp", "-c", "-R", src, dstDir+"/"); err == nil {
		return nil
	}
	return run(ctx, "cp", "-R", src, dstDir+"/")
}

func writeDylib(bin, out string) error {
	f, err := os.Open(bin)
	if err != nil {
		return errors.Wrap(err, "rekordbox")
	}
	defer f.Close()
	slice, err := Arm64Slice(f)
	if err != nil {
		return err
	}
	lib, err := PatchDylib(slice, InstallName)
	if err != nil {
		return err
	}
	return errors.Wrap(os.WriteFile(out, lib, 0o755), "rekordbox: write librb.dylib")
}

func writeSymbols(rt *Runtime, lib string) error {
	b, err := os.ReadFile(lib)
	if err != nil {
		return errors.Wrap(err, "rekordbox: symbols")
	}
	names, err := csrc.ReadFile("csrc/symbols.txt")
	if err != nil {
		return errors.Wrap(err, "rekordbox: symbols")
	}
	header, err := symbolHeader(b, names)
	if err != nil {
		return err
	}
	dir := filepath.Join(rt.Dir, "src", Driver)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.Wrap(err, "rekordbox: symbols")
	}
	return errors.Wrap(os.WriteFile(filepath.Join(dir, "symbols.h"), header, 0o644), "rekordbox: symbols")
}
