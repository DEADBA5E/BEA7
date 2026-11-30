package assets

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/cockroachdb/errors"
)

func appPack(t *testing.T) *Pack {
	t.Helper()
	app := os.Getenv(EnvApp)
	if app == "" {
		app = DefaultApp
	}
	p, err := OpenApp(app)
	if errors.Is(err, ErrNoAssets) {
		t.Skipf("no rekordbox 7 install: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func fatHeader(cpu uint32) []byte {
	b := binary.BigEndian.AppendUint32(nil, 0xcafebabe)
	b = binary.BigEndian.AppendUint32(b, 1)
	b = binary.BigEndian.AppendUint32(b, cpu)
	return append(b, make([]byte, 32)...)
}

func thinNoSymtab() []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0xfeedfacf)
	return append(b, make([]byte, 60)...)
}

func TestTables(t *testing.T) {
	t.Run("decode", func(t *testing.T) {
		for _, tc := range []struct {
			buf  []byte
			name string
		}{
			{buf: nil, name: "empty"},
			{buf: []byte("RBDBNTB2\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), name: "bad-magic"},
			{buf: append([]byte("RBDBNTB1"), 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0), name: "bad-size"},
			{buf: append([]byte("RBDBNTB1"), 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0), name: "wrong-digest"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := DecodeTables(tc.buf); err == nil {
					t.Error("decoded a bad table file")
				}
			})
		}
	})
	t.Run("macho", func(t *testing.T) {
		for _, tc := range []struct {
			buf  []byte
			name string
		}{
			{buf: []byte{0xca, 0xfe}, name: "short"},
			{buf: make([]byte, 64), name: "not-macho"},
			{buf: fatHeader(0x01000007), name: "fat-without-arm64"},
			{buf: fatHeader(cpuTypeARM64), name: "fat-truncated"},
			{buf: thinNoSymtab(), name: "no-symtab"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := parseMachO(tc.buf); err == nil {
					t.Error("parsed a bad Mach-O")
				}
			})
		}
	})
	t.Run("app", func(t *testing.T) {
		p := appPack(t)
		tb, err := p.Tables()
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			check func(t *testing.T)
			name  string
		}{
			{check: func(t *testing.T) {
				if len(tb.States) != NumStates || len(tb.Pointers) != NumPointers || tb.Pointers[0] != 0 {
					t.Errorf("shapes %d, %d", len(tb.States), len(tb.Pointers))
				}
			}, name: "shape"},
			{check: func(t *testing.T) {
				b, err := EncodeTables(tb)
				if err != nil {
					t.Fatal(err)
				}
				tb2, err := DecodeTables(b)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(tb, tb2) {
					t.Error("round trip differs")
				}
			}, name: "round-trip"},
			{check: func(t *testing.T) {
				tb2 := &Tables{Pointers: tb.Pointers, Probabilities: append([]float64(nil), tb.Probabilities...), States: tb.States}
				tb2.Probabilities[7] += 1e-12
				if tb2.Check() == nil {
					t.Error("digest check missed a modified table")
				}
			}, name: "modified"},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
}

func TestPack(t *testing.T) {
	t.Run("app-paths", func(t *testing.T) {
		a := &appFS{app: "/A"}
		for _, tc := range []struct {
			file, name, want string
		}{
			{file: "model8/variables/variables.index", name: "model8", want: "/A/Contents/Resources/models/detect_beat/model8/variables/variables.index"},
			{file: "model7", name: "model7", want: "/A/Contents/Resources/models/detect_beat/model7"},
			{file: "detect_cue_model/samplecnn.onnx", name: "cue", want: "/A/Contents/Resources/models/detect_cue_model/samplecnn.onnx"},
			{file: "model9/x", name: "other"},
			{file: "model8x", name: "prefix"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got, _ := a.real(tc.file); got != tc.want {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		}
	})
	t.Run("open", func(t *testing.T) {
		for _, tc := range []struct {
			err  func() error
			name string
			want error
		}{
			{err: func() error { _, err := OpenApp(filepath.Join(t.TempDir(), "missing.app")); return err }, name: "no-app", want: ErrNoAssets},
			{err: func() error { _, err := (&appFS{app: "/A"}).Open("../x"); return err }, name: "invalid-path", want: fs.ErrInvalid},
			{err: func() error { _, err := (&appFS{app: "/A"}).Open("x"); return err }, name: "unknown-file", want: fs.ErrNotExist},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if err := tc.err(); !errors.Is(err, tc.want) {
					t.Errorf("got %v, want %v", err, tc.want)
				}
			})
		}
	})
	t.Run("dir", func(t *testing.T) {
		src := t.TempDir()
		writeFiles(t, src, map[string]string{
			"dbn_tables.bin":                  "t",
			"detect_cue_model/samplecnn.onnx": "c",
			"model7/saved_model.pb":           "7",
			"model8/.DS_Store":                "x",
			"model8/saved_model.pb":           "8",
		})
		out := t.TempDir()
		bad, err := Export(OpenDir(src), out)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			check func(t *testing.T)
			name  string
		}{
			{check: func(t *testing.T) {
				if len(bad) != 4 {
					t.Errorf("%d mismatches, want 4: %v", len(bad), bad)
				}
			}, name: "unpinned"},
			{check: func(t *testing.T) {
				if _, err := os.Stat(filepath.Join(out, "model8", ".DS_Store")); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("exported a dotfile: %v", err)
				}
			}, name: "skips-dotfiles"},
			{check: func(t *testing.T) {
				if err := OpenDir(out).Verify(); err != nil {
					t.Error(err)
				}
			}, name: "verify"},
			{check: func(t *testing.T) {
				writeFiles(t, out, map[string]string{"model7/saved_model.pb": "changed"})
				if err := OpenDir(out).Verify(); err == nil {
					t.Error("Verify missed a changed file")
				}
			}, name: "verify-tampered"},
			{check: func(t *testing.T) {
				if err := OpenDir(src).Verify(); err == nil {
					t.Error("Verify passed a directory without MANIFEST")
				}
			}, name: "verify-no-manifest"},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
	t.Run("export-app", func(t *testing.T) {
		if testing.Short() {
			t.Skip("copies the 24 MB of rekordbox assets")
		}
		p := appPack(t)
		out := t.TempDir()
		bad, err := Export(p, out)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			check func(t *testing.T)
			name  string
		}{
			{check: func(t *testing.T) {
				if len(bad) != 0 {
					t.Errorf("assets differ from the pinned rekordbox 7.2.14 digests: %v", bad)
				}
			}, name: "pinned"},
			{check: func(t *testing.T) {
				names, err := OpenDir(out).Files()
				if err != nil {
					t.Fatal(err)
				}
				if len(names) != len(Pinned) {
					t.Errorf("%d files, want %d", len(names), len(Pinned))
				}
			}, name: "files"},
			{check: func(t *testing.T) {
				if err := OpenDir(out).Verify(); err != nil {
					t.Error(err)
				}
			}, name: "verify"},
			{check: func(t *testing.T) {
				tb, err := OpenDir(out).Tables()
				if err != nil {
					t.Fatal(err)
				}
				if tb.Digest() != TablesDigest {
					t.Errorf("tables digest %s", tb.Digest())
				}
			}, name: "tables"},
		} {
			t.Run(tc.name, func(t *testing.T) { tc.check(t) })
		}
	})
}

func TestID(t *testing.T) {
	export := func(t *testing.T) string {
		dir := t.TempDir()
		for name := range Pinned {
			p := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	t.Run("changes", func(t *testing.T) {
		for _, tc := range []struct {
			edit func(dir string) error
			name string
			same bool
		}{
			{func(string) error { return nil }, "unchanged", true},
			{func(dir string) error {
				return os.WriteFile(filepath.Join(dir, TablesFile), []byte("other tables"), 0o644)
			}, "size", false},
			{func(dir string) error {
				p := filepath.Join(dir, "model8/saved_model.pb")
				fi, err := os.Stat(p)
				if err != nil {
					return err
				}
				return os.Chtimes(p, fi.ModTime(), fi.ModTime().Add(time.Hour))
			}, "modified", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := export(t)
				before, err := OpenDir(dir).ID()
				if err != nil {
					t.Fatal(err)
				}
				if err := tc.edit(dir); err != nil {
					t.Fatal(err)
				}
				after, err := OpenDir(dir).ID()
				if err != nil {
					t.Fatal(err)
				}
				if (before == after) != tc.same {
					t.Errorf("ID %s before, %s after; want same %v", before, after, tc.same)
				}
			})
		}
	})
	t.Run("missing", func(t *testing.T) {
		dir := export(t)
		if err := os.Remove(filepath.Join(dir, TablesFile)); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenDir(dir).ID(); err == nil {
			t.Error("identified a pack without its tables")
		}
	})
}
