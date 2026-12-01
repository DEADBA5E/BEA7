package ml

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/csquared/deadalyze/client"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
)

func TestML(t *testing.T) {
	t.Run("convert", func(t *testing.T) {
		for name, check := range map[string]func(t *testing.T){
			"bad-grid": func(t *testing.T) {
				for _, ev := range []client.Event{{BPM: 120}, {BPM: 0, Beats: [][2]int64{{1, 0}}}, {BPM: 120, Beats: [][2]int64{{0, 10}}}} {
					if _, err := toGrid(ev); err == nil {
						t.Errorf("%+v: no error", ev)
					}
				}
			},
			"bad-key": func(t *testing.T) {
				for _, bad := range []string{"0A", "13B", "8C", "A", "xA"} {
					if _, err := keyCode(bad); err == nil {
						t.Errorf("%q: no error", bad)
					}
				}
			},
			"bpm-range": func(t *testing.T) {
				s, err := settings(0)
				if err != nil || s["min_bpm"] != int64(70) || s["max_bpm"] != int64(180) {
					t.Errorf("range 0: %v, %v", s, err)
				}
				if _, err := settings(11); err == nil {
					t.Error("range 11: no error")
				}
			},
			"camelot": func(t *testing.T) {
				for camelot, want := range map[string]string{"11B": "A", "12A": "Dbm", "12B": "E", "1A": "Abm", "1B": "B", "5A": "Cm",
					"7A": "Dm", "8A": "Am", "8B": "C", "9b": "G"} {
					code, err := keyCode(camelot)
					if err != nil {
						t.Fatal(err)
					}
					if got := key.Name(*code); got != want {
						t.Errorf("%s: %s, want %s", camelot, got, want)
					}
				}
			},
			"grid": func(t *testing.T) {
				g, err := toGrid(client.Event{BPM: 125.996, Beats: [][2]int64{{4, -263}, {1, 213}, {2, 689}}})
				if err != nil {
					t.Fatal(err)
				}
				if g.BPM != 12600 || len(g.Beats) != 2 || g.Beats[0].Ms != 213 || g.Beats[0].Num != 1 || g.Beats[1].BPM != 12600 {
					t.Errorf("grid %+v", g)
				}
			},
			"no-key": func(t *testing.T) {
				if code, err := keyCode(""); code != nil || err != nil {
					t.Errorf("no key: %v, %v", code, err)
				}
			},
			"unimplemented": func(t *testing.T) {
				if _, err := New().Waveform(context.Background(), &backend.Audio{}); err != backend.ErrUnimplemented {
					t.Errorf("waveform: %v", err)
				}
			},
		} {
			t.Run(name, func(t *testing.T) { check(t) })
		}
	})
	t.Run("engine", func(t *testing.T) {
		if testing.Short() {
			t.Skip("downloads, extracts and runs a fake engine")
		}
		if runtime.GOOS == "windows" {
			t.Skip("the fake engine is a shell script")
		}
		for name, check := range map[string]func(t *testing.T){"analyze": analyzeFake} {
			t.Run(name, func(t *testing.T) { check(t) })
		}
	})
	t.Run("install", func(t *testing.T) {
		for name, entries := range map[string][]entry{
			"absolute-symlink": {{link: "/etc/passwd", name: "top/abs", typ: tar.TypeSymlink}},
			"dangling-symlink": {{link: "missing", name: "top/link", typ: tar.TypeSymlink}},
			"escape":           {{body: "x", mode: 0o644, name: "../escape", typ: tar.TypeReg}},
			"escape-symlink":   {{link: "../../outside", name: "top/link", typ: tar.TypeSymlink}},
			"hardlink-chain": {
				{link: "..", name: "top/a/y", typ: tar.TypeSymlink},
				{link: "y/../..", name: "top/a/z", typ: tar.TypeSymlink},
				{link: "top/a/z/secret", name: "top/stolen", typ: tar.TypeLink},
			},
			"symlink-chain": {
				{link: "..", name: "top/a/y", typ: tar.TypeSymlink},
				{link: "y/..", name: "top/a/z", typ: tar.TypeSymlink},
				{body: "x", mode: 0o644, name: "top/a/z/escape", typ: tar.TypeReg},
			},
			"symlink-chain-target": {
				{link: "..", name: "top/a/y", typ: tar.TypeSymlink},
				{link: "y/../..", name: "top/a/z", typ: tar.TypeSymlink},
			},
		} {
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "a.tar.gz")
				secret := filepath.Join(dir, "secret")
				if err := errorsJoin(os.WriteFile(path, archive(t, entries), 0o644), os.WriteFile(secret, nil, 0o600)); err != nil {
					t.Fatal(err)
				}
				root := filepath.Join(dir, "root")
				if err := extract(path, root); err == nil {
					t.Error("extracted")
				}
				if linked(t, root, secret) {
					t.Error("hard-linked a file outside the archive")
				}
			})
		}
		for name, c := range map[string]struct {
			release string
			sum     string
			want    string
		}{
			"bad-version":      {release: "../ml-test", want: "release version"},
			"checksum":         {release: "ml-test", sum: sha([]byte("other")), want: "sha256"},
			"version-mismatch": {release: "ml-other", want: "answers version"},
		} {
			t.Run(name, func(t *testing.T) {
				tarball := bundle(t)
				sum := c.sum
				if sum == "" {
					sum = sha(tarball)
				}
				b := testBackend(t, serve(t, tarball, sum))
				b.in.release = c.release
				if _, err := b.start(context.Background()); err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("start: %v, want %q", err, c.want)
				}
			})
		}
		for name, release := range map[string]string{"latest": "latest"} {
			t.Run(name, func(t *testing.T) {
				b := testBackend(t, serve(t, bundle(t), ""))
				b.in.release = release
				if info, err := b.Info(context.Background()); err != nil || backend.Cacheable(info.Version) {
					t.Errorf("info %+v, %v: cacheable before install", info, err)
				}
			})
		}
	})
}

const fakeEngine = `#!/bin/sh
case "$1" in
describe) echo '{"protocols":[1],"engine":{"impl":"fake","version":"0"},"recipe":"r","tasks":["grid","key"]}' ;;
analyze)
  cat > request.json
  echo '{"seq":1,"event":"batch_started","items":["1"]}'
  echo '{"seq":2,"event":"grid","id":"1","bpm":128.0,"beats_per_bar":4,"beats":[[1,100],[2,569],[3,1038]]}'
  echo '{"seq":3,"event":"key","id":"1","camelot":"7A","label":"D minor"}'
  echo '{"seq":4,"event":"item_done","id":"1","tasks":{"grid":"ok","key":"ok"}}'
  echo '{"seq":5,"event":"batch_done","items":1,"ok":1}'
  ;;
esac
`

func platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

type entry struct {
	body string
	link string
	mode int64
	name string
	typ  byte
}

func archive(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Linkname: e.link, Mode: e.mode, Name: e.name, Size: int64(len(e.body)), Typeflag: e.typ}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := errorsJoin(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func linked(t *testing.T, root, outside string) bool {
	t.Helper()
	want, err := os.Stat(outside)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := os.Stat(path); err == nil && os.SameFile(fi, want) {
				found = true
			}
		}
		return nil
	})
	return found
}

func errorsJoin(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func bundle(t *testing.T) []byte {
	top := "deadca7-ml-" + strings.ReplaceAll(platform(), "/", "-") + "/"
	return archive(t, []entry{
		{mode: 0o755, name: top, typ: tar.TypeDir},
		{body: `{"version":"ml-test","engine":"bin/engine","protocols":[1]}`, mode: 0o644, name: top + "manifest.json", typ: tar.TypeReg},
		{body: fakeEngine, mode: 0o755, name: top + "bin/engine", typ: tar.TypeReg},
		{link: "engine", name: top + "bin/engine-link", typ: tar.TypeSymlink},
	})
}

func serve(t *testing.T, tarball []byte, sum string) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/manifest.json"):
			a := asset{Name: "bundle.tar.gz", SHA256: sum, URL: srv.URL + "/bundle.tar.gz"}
			_ = json.NewEncoder(w).Encode(manifest{Assets: map[string]asset{platform(): a}, Version: "ml-test"})
		case r.URL.Path == "/bundle.tar.gz":
			_, _ = w.Write(tarball)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func testBackend(t *testing.T, srv *httptest.Server) *Backend {
	t.Setenv(EnvBundle, "")
	return &Backend{in: &installer{client: srv.Client(), dir: t.TempDir(), platform: platform(), progress: io.Discard,
		release: "ml-test", repo: srv.URL}}
}

func analyzeFake(t *testing.T) {
	tarball := bundle(t)
	b := testBackend(t, serve(t, tarball, sha(tarball)))
	audio := filepath.Join(t.TempDir(), "track.mp3")
	if err := os.WriteFile(audio, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := b.Info(context.Background())
	if err != nil || info.Name != "ml" || info.Version != "ml-test" {
		t.Fatalf("info %+v, %v", info, err)
	}
	r, err := b.Analyze(context.Background(), &backend.Request{BPMRange: 4, Path: audio, Stages: []backend.Stage{backend.Key}})
	if err != nil {
		t.Fatal(err)
	}
	if r.BPM != 12800 || len(r.Beats) != 3 || r.Beats[2].Ms != 1038 || r.Key == nil || key.Name(*r.Key) != "Dm" {
		t.Errorf("result %+v", r)
	}
	var req client.Request
	data, err := os.ReadFile(filepath.Join(b.engine.Root, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &req); err != nil {
		t.Fatal(err)
	}
	if req.Settings["min_bpm"] != 68.0 || req.Settings["max_bpm"] != 135.0 || req.Items[0].Audio != audio ||
		strings.Join(req.Items[0].Tasks, ",") != "grid,key" {
		t.Errorf("request %s", data)
	}
	if _, err := os.Lstat(filepath.Join(b.engine.Root, "bin", "engine-link")); err != nil {
		t.Error(err)
	}
}
