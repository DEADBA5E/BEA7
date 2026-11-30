package fixture

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
	"github.com/cockroachdb/errors"
)

const (
	EnvCollection = "RB_COLLECTION"
	EnvDownload   = "RB_WIRED_DOWNLOAD"
	EnvWired      = "RB_WIRED"
)

func WiredPath(t testing.TB, tr golden.Track) string {
	t.Helper()
	return filepath.Join(Wired(t), tr.File)
}

func Wired(t testing.TB) string {
	t.Helper()
	if dir := os.Getenv(EnvWired); dir != "" {
		if missing := absent(dir); len(missing) > 0 {
			t.Skipf("%s=%s lacks %d Wired CD tracks (%s)", EnvWired, dir, len(missing), missing[0].File)
		}
		return dir
	}
	home, _ := os.UserHomeDir()
	if dir := filepath.Join(home, "Downloads", golden.WiredItem); len(absent(dir)) == 0 {
		return dir
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Skipf("no Wired CD audio and no cache directory: %v", err)
	}
	dir := filepath.Join(cache, "deadbea7", "wired")
	missing := absent(dir)
	if len(missing) == 0 {
		return dir
	}
	if _, err := assets.Open(); err != nil && os.Getenv(EnvDownload) != "1" {
		t.Skipf("Wired CD audio not found: set %s, or install rekordbox (or set %s=1) to download it to %s", EnvWired, EnvDownload, dir)
	}
	downloadMu.Lock()
	defer downloadMu.Unlock()
	for _, tr := range absent(dir) {
		t.Logf("downloading %s%s", golden.WiredURL, tr.File)
		if err := download(dir, tr); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var downloadMu sync.Mutex

func absent(dir string) []golden.Track {
	var out []golden.Track
	for _, tr := range golden.Wired() {
		if fi, err := os.Stat(filepath.Join(dir, tr.File)); err != nil || fi.Size() != tr.Size {
			out = append(out, tr)
		}
	}
	return out
}

func download(dir string, tr golden.Track) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.Wrap(err, "wired")
	}
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Get(golden.WiredURL + tr.File)
	if err != nil {
		return errors.Wrapf(err, "wired: %s", tr.File)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.Newf("wired: %s: %s", tr.File, resp.Status)
	}
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return errors.Wrap(err, "wired")
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errors.Wrapf(err, "wired: %s", tr.File)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != tr.SHA256 {
		return errors.Newf("wired: %s has sha256 %s, want %s", tr.File, got, tr.SHA256)
	}
	return errors.Wrap(os.Rename(f.Name(), filepath.Join(dir, tr.File)), "wired")
}

func CollectionPath(t testing.TB, tr golden.CollectionTrack) string {
	t.Helper()
	collectionOnce.Do(indexCollection)
	for _, p := range collectionBySize[tr.Size] {
		b, err := os.ReadFile(p)
		if err == nil && SHA256(b) == tr.SHA256 {
			return p
		}
	}
	t.Skipf("collection track %s (%s) not found under %s (set %s to a music folder)", tr.ID, tr.Cause, collectionRoot(), EnvCollection)
	return ""
}

var (
	collectionBySize map[int64][]string
	collectionOnce   sync.Once
)

func collectionRoot() string {
	if d := os.Getenv(EnvCollection); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Music")
}

func indexCollection() {
	want := map[int64]bool{}
	for _, tr := range golden.Collection() {
		want[tr.Size] = true
	}
	collectionBySize = map[int64][]string{}
	_ = filepath.WalkDir(collectionRoot(), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil && want[fi.Size()] {
			collectionBySize[fi.Size()] = append(collectionBySize[fi.Size()], p)
		}
		return nil
	})
}
