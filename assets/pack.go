package assets

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
)

const (
	DefaultApp = "/Applications/rekordbox 7/rekordbox.app"
	EnvApp     = "RB_APP"
	EnvDir     = "RB_ASSETS"
	TablesFile = "dbn_tables.bin"
)

var Pinned = map[string]string{
	"dbn_tables.bin": "a77b02d16e3c803f0e632c7b66986e40c5c1338daecdddcf8bccc6beaf953067",
	"detect_cue_model/cue_prediction_model_no_abs_position.onnx": "288305d581e941e5dbde32bace4f3f71bc651c03621d422c6b4bf17eb04e8bd7",
	"detect_cue_model/samplecnn.onnx":                            "3eb5d897a615d84727d48ee94ddec48370d674548fadcf8a93fafd1ff0a02bfc",
	"model7/keras_metadata.pb":                                   "41b7d1c17876465b4bbe240e999d9d1e3e0687ff467a42488654f1e87bcc6b55",
	"model7/saved_model.pb":                                      "ea7b5e7c3567525bb9b0eff1238c13b9d4ab8336399e0f2dd3301528a9dc936a",
	"model7/variables/variables.data-00000-of-00001":             "7ddbbfaf22feab99687d8fdc6e1f72b46e3937b7a4e006e320be8888d85b2e4c",
	"model7/variables/variables.index":                           "8c5864c2e5ae076117ac7fbbe2fe090d0983801238b837525425a5233a9804af",
	"model8/keras_metadata.pb":                                   "89d63710656f1858bd78266e6449e14ef740f03046186f8926a0bb8acc4528cf",
	"model8/saved_model.pb":                                      "09baf025fb561d27264a6f26522e12037fd2f37bf1db378c7edf9366116c49dd",
	"model8/variables/variables.data-00000-of-00001":             "ec2cef99d55076b46ec54dd4f51c0bd2d8e8344aeaf96a85166e9062b014604e",
	"model8/variables/variables.index":                           "f3041d936e049d5cb4c206c58f9298ba131e247dcac4f2e696255a706df34fa1",
}

var ErrNoAssets = errors.New("assets: no rekordbox assets: build with -tags embedassets, set RB_ASSETS to an exported asset directory, or install rekordbox 7 (RB_APP)")

type Pack struct {
	FS     fs.FS
	Source string
}

var (
	defaultErr  error
	defaultOnce sync.Once
	defaultPack *Pack
)

func Open() (*Pack, error) {
	defaultOnce.Do(func() { defaultPack, defaultErr = open() })
	return defaultPack, defaultErr
}

func open() (*Pack, error) {
	if embedded != nil {
		return &Pack{FS: embedded, Source: "embedded"}, nil
	}
	if d := os.Getenv(EnvDir); d != "" {
		return OpenDir(d), nil
	}
	app := os.Getenv(EnvApp)
	if app == "" {
		app = DefaultApp
	}
	return OpenApp(app)
}

func OpenDir(dir string) *Pack { return &Pack{FS: os.DirFS(dir), Source: "dir:" + dir} }

func OpenApp(app string) (*Pack, error) {
	if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "rekordbox")); err != nil {
		return nil, errors.Mark(errors.Wrap(err, "assets"), ErrNoAssets)
	}
	return &Pack{FS: &appFS{app: app}, Source: "app:" + app}, nil
}

// ! ID identifies the pack's contents cheaply, by each pinned file's size and modification time, so
// ! results computed from one install or export are not reused for another.
func (p *Pack) ID() (string, error) {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(Pinned)) {
		fi, err := fs.Stat(p.FS, name)
		if err != nil {
			return "", errors.Wrap(err, "assets")
		}
		fmt.Fprintf(h, "%s %d %d\n", name, fi.Size(), fi.ModTime().UnixNano())
	}
	return hex.EncodeToString(h.Sum(nil))[:12], nil
}

func (p *Pack) Tables() (*Tables, error) {
	b, err := fs.ReadFile(p.FS, TablesFile)
	if err != nil {
		return nil, errors.Wrap(err, "assets")
	}
	return DecodeTables(b)
}

func (p *Pack) Verify() error {
	m, err := fs.ReadFile(p.FS, "MANIFEST")
	if err != nil {
		if strings.HasPrefix(p.Source, "app:") {
			return nil
		}
		return errors.Wrap(err, "assets")
	}
	sc := bufio.NewScanner(bytes.NewReader(m))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		b, err := fs.ReadFile(p.FS, f[1])
		if err != nil {
			return errors.Wrap(err, "assets")
		}
		if s := sha256.Sum256(b); hex.EncodeToString(s[:]) != f[0] {
			return errors.Newf("assets: %s: checksum mismatch", f[1])
		}
	}
	return nil
}

func (p *Pack) Files() ([]string, error) {
	var names []string
	for _, root := range []string{"model8", "model7", "detect_cue_model"} {
		if err := fs.WalkDir(p.FS, root, func(n string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && !strings.HasPrefix(d.Name(), ".") {
				names = append(names, n)
			}
			return nil
		}); err != nil {
			return nil, errors.Wrap(err, "assets")
		}
	}
	names = append(names, TablesFile)
	slices.Sort(names)
	return names, nil
}

type Mismatch struct {
	Digest string
	Name   string
}

func Export(p *Pack, out string) ([]Mismatch, error) {
	names, err := p.Files()
	if err != nil {
		return nil, err
	}
	var manifest strings.Builder
	var bad []Mismatch
	for _, n := range names {
		b, err := fs.ReadFile(p.FS, n)
		if err != nil {
			return nil, errors.Wrap(err, "assets")
		}
		s := sha256.Sum256(b)
		d := hex.EncodeToString(s[:])
		if Pinned[n] != d {
			bad = append(bad, Mismatch{Digest: d, Name: n})
		}
		dst := filepath.Join(out, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, errors.Wrap(err, "assets")
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return nil, errors.Wrap(err, "assets")
		}
		manifest.WriteString(d + "  " + n + "\n")
	}
	if err := os.WriteFile(filepath.Join(out, "MANIFEST"), []byte(manifest.String()), 0o644); err != nil {
		return nil, errors.Wrap(err, "assets")
	}
	return bad, nil
}

type appFS struct {
	app    string
	err    error
	once   sync.Once
	tables []byte
}

func (a *appFS) real(name string) (string, bool) {
	switch {
	case name == "model8" || strings.HasPrefix(name, "model8/"), name == "model7" || strings.HasPrefix(name, "model7/"):
		return path.Join(a.app, "Contents/Resources/models/detect_beat", name), true
	case name == "detect_cue_model" || strings.HasPrefix(name, "detect_cue_model/"):
		return path.Join(a.app, "Contents/Resources/models", name), true
	}
	return "", false
}

func (a *appFS) Stat(name string) (fs.FileInfo, error) {
	if name == TablesFile {
		return os.Stat(path.Join(a.app, "Contents/MacOS/rekordbox"))
	}
	if p, ok := a.real(name); ok {
		return os.Stat(p)
	}
	return nil, &fs.PathError{Err: fs.ErrNotExist, Op: "stat", Path: name}
}

func (a *appFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Err: fs.ErrInvalid, Op: "open", Path: name}
	}
	if name == TablesFile {
		a.once.Do(func() {
			t, err := ReadMachO(path.Join(a.app, "Contents/MacOS/rekordbox"))
			if err != nil {
				a.err = err
				return
			}
			a.tables, a.err = EncodeTables(t)
		})
		if a.err != nil {
			return nil, a.err
		}
		return &memFile{name: name, r: bytes.NewReader(a.tables)}, nil
	}
	if p, ok := a.real(name); ok {
		return os.Open(p)
	}
	return nil, &fs.PathError{Err: fs.ErrNotExist, Op: "open", Path: name}
}

type memFile struct {
	name string
	r    *bytes.Reader
}

func (f *memFile) Close() error               { return nil }
func (f *memFile) Read(b []byte) (int, error) { return f.r.Read(b) }
func (f *memFile) Stat() (fs.FileInfo, error) { return memInfo{name: f.name, size: f.r.Size()}, nil }

type memInfo struct {
	name string
	size int64
}

func (i memInfo) IsDir() bool        { return false }
func (i memInfo) ModTime() time.Time { return time.Time{} }
func (i memInfo) Mode() fs.FileMode  { return 0o444 }
func (i memInfo) Name() string       { return path.Base(i.name) }
func (i memInfo) Size() int64        { return i.size }
func (i memInfo) Sys() any           { return nil }
