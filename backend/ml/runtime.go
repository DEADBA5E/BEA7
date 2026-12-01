package ml

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cockroachdb/errors"
)

const (
	EnvBundle  = "DEADCA7_BUNDLE"
	EnvDir     = "DEADBEA7_ML_DIR"
	EnvRelease = "DEADBEA7_ML_RELEASE"

	Release = "ml-v0.3.3"
	Repo    = "https://github.com/csquared/DEADBEA7"
)

var pinned = map[string]string{
	"darwin/arm64": "6ebae7b6368e1836f1ac6eaffb19f26b6b38e6f99038c8ba00b840f626d4f419",
	"linux/amd64":  "82c386d15750ffd6c2871f4ccb1eaaee492c0071340e7b18c07f8289a9d05dc8",
}

type asset struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
}

type manifest struct {
	Assets  map[string]asset `json:"assets"`
	Version string           `json:"version"`
}

type installer struct {
	client   *http.Client
	dir      string
	platform string
	progress io.Writer
	release  string
	repo     string
}

func defaultInstaller() (*installer, error) {
	dir := os.Getenv(EnvDir)
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return nil, errors.Wrap(err, "ml: no directory for the runtime; set "+EnvDir)
		}
		dir = filepath.Join(cache, "deadbea7", "ml")
	}
	release := os.Getenv(EnvRelease)
	if release == "" {
		release = Release
	}
	return &installer{client: http.DefaultClient, dir: dir, platform: runtime.GOOS + "/" + runtime.GOARCH,
		progress: os.Stderr, release: release, repo: Repo}, nil
}

func (in *installer) manifestURL() string {
	if in.release == "latest" {
		return in.repo + "/releases/latest/download/manifest.json"
	}
	return in.repo + "/releases/download/" + in.release + "/manifest.json"
}

func (in *installer) root(version string) string {
	return filepath.Join(in.dir, version, "deadca7-ml-"+strings.ReplaceAll(in.platform, "/", "-"))
}

func (in *installer) installed() (string, bool) {
	if in.release == "latest" {
		return "", false
	}
	root := in.root(in.release)
	_, err := os.Stat(filepath.Join(root, "manifest.json"))
	return root, err == nil
}

func (in *installer) install(ctx context.Context) (string, error) {
	if root, ok := in.installed(); ok {
		return root, nil
	}
	if err := checkVersion(in.release); err != nil {
		return "", err
	}
	var m manifest
	if err := in.getJSON(ctx, in.manifestURL(), &m); err != nil {
		return "", err
	}
	if err := checkVersion(m.Version); err != nil {
		return "", err
	}
	if in.release != "latest" && m.Version != in.release {
		return "", errors.Newf("ml: release %s answers version %q", in.release, m.Version)
	}
	a, ok := m.Assets[in.platform]
	if !ok {
		return "", errors.Newf("ml: release %s has no runtime for %s", m.Version, in.platform)
	}
	if in.release == Release && a.SHA256 != pinned[in.platform] {
		return "", errors.Newf("ml: release %s lists sha256 %s for %s, want %s", m.Version, a.SHA256, a.Name, pinned[in.platform])
	}
	if strings.ContainsAny(a.Name, `/\`) || a.Name == ".." || a.Name == "" {
		return "", errors.Newf("ml: release %s names its runtime %q", m.Version, a.Name)
	}
	root := in.root(m.Version)
	if _, err := os.Stat(filepath.Join(root, "manifest.json")); err == nil {
		return root, nil
	}
	if err := os.MkdirAll(in.dir, 0o755); err != nil {
		return "", errors.Wrap(err, "ml")
	}
	tmp, err := os.MkdirTemp(in.dir, ".install-")
	if err != nil {
		return "", errors.Wrap(err, "ml")
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, a.Name)
	if err := in.download(ctx, a, archive); err != nil {
		return "", err
	}
	extracted := filepath.Join(tmp, "root")
	if err := extract(archive, extracted); err != nil {
		return "", errors.Wrapf(err, "ml: extract %s", a.Name)
	}
	if err := os.Rename(extracted, filepath.Join(in.dir, m.Version)); err != nil {
		if _, serr := os.Stat(filepath.Join(root, "manifest.json")); serr == nil {
			return root, nil
		}
		return "", errors.Wrap(err, "ml")
	}
	if _, err := os.Stat(filepath.Join(root, "manifest.json")); err != nil {
		return "", errors.Newf("ml: %s holds no %s", a.Name, filepath.Base(root))
	}
	return root, nil
}

func checkVersion(v string) error {
	if v == "" || v == "." || strings.Contains(v, "..") || strings.ContainsAny(v, `/\`) {
		return errors.Newf("ml: release version %q", v)
	}
	return nil
}

func (in *installer) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errors.Wrap(err, "ml")
	}
	resp, err := in.client.Do(req)
	if err != nil {
		return nil, errors.Wrap(err, "ml")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, errors.Newf("ml: GET %s: %s", url, resp.Status)
	}
	return resp, nil
}

func (in *installer) getJSON(ctx context.Context, url string, v any) error {
	resp, err := in.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return errors.Wrapf(json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v), "ml: %s", url)
}

func (in *installer) download(ctx context.Context, a asset, path string) error {
	resp, err := in.get(ctx, a.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return errors.Wrap(err, "ml")
	}
	defer f.Close()
	fmt.Fprintf(in.progress, "ml: downloading %s (%d MB)\n", a.URL, resp.ContentLength>>20)
	h := sha256.New()
	w := &progressWriter{name: a.Name, out: in.progress, total: resp.ContentLength}
	if _, err := io.Copy(io.MultiWriter(f, h, w), resp.Body); err != nil {
		return errors.Wrapf(err, "ml: download %s", a.Name)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != a.SHA256 {
		return errors.Newf("ml: %s has sha256 %s, want %s", a.Name, got, a.SHA256)
	}
	return errors.Wrap(f.Close(), "ml")
}

type progressWriter struct {
	last  time.Time
	n     int64
	name  string
	out   io.Writer
	total int64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if now := time.Now(); now.Sub(p.last) >= 10*time.Second {
		p.last = now
		fmt.Fprintf(p.out, "ml: %s: %d of %d MB\n", p.name, p.n>>20, p.total>>20)
	}
	return len(b), nil
}

func extract(archive, dst string) error {
	if err := unpack(archive, dst); err != nil {
		return err
	}
	return linksInside(dst)
}

func unpack(archive, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		path, err := inside(dst, h.Name)
		if err != nil {
			return err
		}
		if err := noSymlinkParent(dst, path); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(path, 0o755)
		case tar.TypeReg:
			err = writeFile(path, tr, h.FileInfo().Mode().Perm())
		case tar.TypeSymlink:
			if _, err = inside(dst, filepath.Join(filepath.Dir(h.Name), h.Linkname)); err == nil && !filepath.IsAbs(h.Linkname) {
				err = errors.CombineErrors(os.MkdirAll(filepath.Dir(path), 0o755), os.Symlink(h.Linkname, path))
			} else {
				err = errors.Newf("symlink %s -> %s leaves the archive", h.Name, h.Linkname)
			}
		case tar.TypeLink:
			var target string
			if target, err = regularInside(dst, h.Linkname); err == nil {
				err = errors.CombineErrors(os.MkdirAll(filepath.Dir(path), 0o755), os.Link(target, path))
			}
		}
		if err != nil {
			return err
		}
	}
}

func inside(dst, name string) (string, error) {
	path := filepath.Join(dst, name)
	if rel, err := filepath.Rel(dst, path); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.Newf("%s leaves the archive", name)
	}
	return path, nil
}

func regularInside(dst, name string) (string, error) {
	path, err := inside(dst, name)
	if err != nil {
		return "", err
	}
	if err := noSymlinkParent(dst, path); err != nil {
		return "", err
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return "", errors.Newf("hard link to %s, not a file in the archive", name)
	}
	return path, nil
}

func linksInside(dst string) error {
	root, err := filepath.EvalSymlinks(dst)
	if err != nil {
		return err
	}
	return filepath.WalkDir(dst, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink == 0 {
			return err
		}
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return errors.Wrapf(err, "symlink %s", path)
		}
		if _, err := inside(root, mustRel(root, target)); err != nil {
			return errors.Newf("symlink %s resolves outside the archive", path)
		}
		return nil
	})
}

func mustRel(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return ".."
	}
	return rel
}

func noSymlinkParent(dst, path string) error {
	for dir := filepath.Dir(path); dir != dst && strings.HasPrefix(dir, dst); dir = filepath.Dir(dir) {
		if fi, err := os.Lstat(dir); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return errors.Newf("%s is under the symlink %s", path, dir)
		}
	}
	return nil
}

func writeFile(path string, r io.Reader, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.CombineErrors(err, f.Close())
}
