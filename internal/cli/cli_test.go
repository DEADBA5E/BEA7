package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	format "github.com/DEADBA5E/CDB"
	"github.com/DEADBA5E/CDB/folder"
	"github.com/DEADBA5E/CDB/source"
	cdb "github.com/DEADBA5E/CDB/v2"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/library"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, err bytes.Buffer
	code = New(&out, &err).Run(t.Context(), args, &out, &err)
	return code, out.String(), err.String()
}

func writeMP3(t *testing.T, path, title string) {
	t.Helper()
	text := append([]byte{3}, title...)
	b := append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, byte(10 + len(text)), 'T', 'I', 'T', '2', 0, 0, 0, byte(len(text)), 0, 0}, text...)
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x00})
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, bytes.Repeat(frame, 20)...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func music(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeMP3(t, filepath.Join(root, "a.mp3"), "A")
	writeMP3(t, filepath.Join(root, "sub", "b.mp3"), "B")
	return root
}

func analyzed(t *testing.T, root string, bpm map[string]int32) string {
	t.Helper()
	path := filepath.Join(root, "music.cdb")
	db, err := cdb.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := folder.Sync(t.Context(), db, root); err != nil {
		t.Fatal(err)
	}
	tracks, err := library.Tracks(t.Context(), db, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, engine := range []analyze.Backend{analyze.Go, analyze.Rekordbox} {
		for _, tr := range tracks {
			r := &analyze.Result{BPM: bpm[string(engine)+" "+tr.Path], Path: tr.Path}
			if r.BPM == 0 {
				continue
			}
			if err := library.Save(t.Context(), db, tr.UUID, r, library.Source{Provider: library.ProviderOf(engine), Version: "1"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return path
}

func TestRun(t *testing.T) {
	t.Run("help", func(t *testing.T) {
		for name, args := range map[string][]string{"command": {"analyze", "-h"}, "long-flag": {"--help"}, "top": {"-h"}, "word": {"help"}} {
			t.Run(name, func(t *testing.T) {
				code, out, stderr := run(t, args...)
				if code != 0 || stderr != "" || !strings.Contains(New(io.Discard, io.Discard).Help(), "-h\n"+out) {
					t.Errorf("exit %d, stderr %q, stdout %q, want the contract's help", code, stderr, out)
				}
			})
		}
	})
	t.Run("usage", func(t *testing.T) {
		for _, tc := range []struct {
			args []string
			name string
			want string
		}{
			{name: "none", want: `Run "deadbea7 -h"`},
			{args: []string{"beats", "a.mp3"}, name: "unknown-command", want: `unknown command "beats"`},
			{args: []string{"use"}, name: "no-engine", want: "want ENGINE [SRC...]"},
			{args: []string{"analyze", "a.mp3", "-range", "3"}, name: "unknown-flag", want: "-range"},
			{args: []string{"analyze", "-bpm-range", "50-60"}, name: "bpm-range", want: "not one of rekordbox's BPM ranges"},
			{args: []string{"analyze", "-engine", "go,"}, name: "engine", want: "no engine name"},
			{args: []string{"analyze", "-json", "-engine", "go,rekordbox"}, name: "json-engines", want: "-json takes one engine"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if code, out, stderr := run(t, tc.args...); code != 2 || out != "" || !strings.Contains(stderr, tc.want) {
					t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, out, stderr, tc.want)
				}
			})
		}
	})
	t.Run("unknown-engine", func(t *testing.T) {
		root := music(t)
		code, _, stderr := run(t, "analyze", root, "-engine", "tensorflow")
		if _, err := os.Stat(filepath.Join(root, source.DefaultLibrary)); code != 1 || !strings.Contains(stderr, "no tensorflow engine; found go") || err == nil {
			t.Errorf("exit %d, stderr %q, library made: %t", code, stderr, err == nil)
		}
	})
}

func TestAnalyze(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.mp3", "b.mp3"} {
		writeMP3(t, filepath.Join(root, name), name)
		if err := os.Truncate(filepath.Join(root, name), 40); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("json", func(t *testing.T) {
		code, out, stderr := run(t, "analyze", "-json", root)
		if code != 1 || out != "" || strings.Count(stderr, "deadbea7: ") != 2 {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
		}
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(root, link); err != nil {
			t.Fatal(err)
		}
		if _, _, linked := run(t, "analyze", "-json", link); strings.Count(linked, "deadbea7: ") != 2 || strings.Contains(linked, "no audio files") {
			t.Errorf("through a symlink: stderr %q", linked)
		}
		if libs, err := filepath.Glob(filepath.Join(root, "*.cdb")); err != nil || len(libs) != 0 {
			t.Errorf("libraries %v, %v", libs, err)
		}
	})
	t.Run("failed-files", func(t *testing.T) {
		code, out, stderr := run(t, "analyze", root)
		if code != 1 || !strings.Contains(out, "2 files added") || !strings.Contains(out, "go: 0 analyzed, 2 failed, 0 up to date") || strings.Count(stderr, "deadbea7: ") != 2 {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
		}
		if !strings.Contains(out, "  go failed: a.mp3: ") || !strings.Contains(out, "  go failed: b.mp3: ") || !strings.HasSuffix(out, "go: 0 analyzed, 2 failed, 0 up to date\n") {
			t.Errorf("stdout %q, want each failed track and its reason before the summary line", out)
		}
	})
}

func TestCompareAndUse(t *testing.T) {
	root := music(t)
	lib := analyzed(t, root, map[string]int32{"go a.mp3": 12000, "go sub/b.mp3": 7000, "rekordbox a.mp3": 12000, "rekordbox sub/b.mp3": 14000})
	t.Run("differences", func(t *testing.T) {
		code, out, _ := run(t, "compare", lib)
		if code != 0 || !strings.Contains(out, "go and rekordbox: bpm") || strings.Contains(out, "120.00") || !strings.Contains(out, "BPM agrees on 1 of 2 tracks") {
			t.Errorf("exit %d, %s", code, out)
		}
	})
	t.Run("all", func(t *testing.T) {
		if _, out, _ := run(t, "compare", "-all", lib); !strings.Contains(out, "120.00 *") {
			t.Error(out)
		}
	})
	t.Run("json", func(t *testing.T) {
		if _, out, _ := run(t, "compare", "-json", lib); strings.Count(out, "\n") != 1 || !strings.Contains(out, `"path":"sub/b.mp3"`) || !strings.Contains(out, `"differences":["go and rekordbox: bpm`) {
			t.Error(out)
		}
	})
	t.Run("use-file", func(t *testing.T) {
		if code, out, stderr := run(t, "use", "rekordbox", filepath.Join(root, "sub", "b.mp3")); code != 0 || !strings.Contains(out, "current for 1 tracks") {
			t.Errorf("exit %d, %s %s", code, out, stderr)
		}
		if _, out, _ := run(t, "compare", "-all", lib); !strings.Contains(out, "140.00 *") || !strings.Contains(out, "120.00 *  120.00") {
			t.Error(out)
		}
	})
	t.Run("use-missing", func(t *testing.T) {
		if code, _, stderr := run(t, "use", "ml", lib); code != 1 || !strings.Contains(stderr, "-engine ml") {
			t.Errorf("exit %d, %s", code, stderr)
		}
	})
	t.Run("use-imported", func(t *testing.T) {
		if code, _, stderr := run(t, "use", "imported", lib); code != 1 || !strings.Contains(stderr, "device import") || strings.Contains(stderr, "-engine") {
			t.Errorf("exit %d, %s", code, stderr)
		}
	})
	t.Run("nothing-saved", func(t *testing.T) {
		if code, _, stderr := run(t, "compare", music(t)); code != 1 || !strings.Contains(stderr, "no library yet") {
			t.Errorf("exit %d, %s", code, stderr)
		}
	})
}

// ! sample copies CDB's 2.0 sample library, whose one track is Artist/Album/Track.mp3, imported from a device.
func sample(t *testing.T) string {
	t.Helper()
	module, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/DEADBA5E/CDB").Output()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(module)), "testdata", "samples", "v2.0.cdb"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "old library.cdb")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// ! keeps returns a check that the file's bytes stay the same.
func keeps(t *testing.T, path string) func() {
	t.Helper()
	read := func() []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := read()
	return func() {
		t.Helper()
		if !bytes.Equal(before, read()) {
			t.Error("the library changed")
		}
	}
}

func version(t *testing.T, path string) string {
	t.Helper()
	v, err := format.FileVersion(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return v.String()
}

func TestOlderLibrary(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		lib := sample(t)
		unchanged := keeps(t, lib)
		if code, out, stderr := run(t, "compare", "-all", lib); code != 0 || !strings.Contains(out, "123.45") {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
		}
		unchanged()
		if code, _, stderr := run(t, "analyze", "-json", lib); code != 1 || !strings.Contains(stderr, filepath.Join("Artist", "Album", "Track.mp3")) {
			t.Errorf("exit %d, stderr %q, want the library's track analyzed", code, stderr)
		}
		unchanged()
	})
	t.Run("write", func(t *testing.T) {
		lib := sample(t)
		unchanged := keeps(t, lib)
		for name, args := range map[string][]string{
			"analyze": {"analyze", lib}, "fill": {"analyze", "-fill", lib}, "force": {"analyze", "-force", lib}, "use": {"use", "rekordbox", lib},
		} {
			t.Run(name, func(t *testing.T) {
				code, out, stderr := run(t, args...)
				if code != 1 || out != "" || !strings.Contains(stderr, "library is CDB 2.0: run `cdb migrate '") || !strings.HasSuffix(stderr, "old library.cdb'`\n") {
					t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
				}
				unchanged()
			})
		}
	})
	t.Run("migrate", func(t *testing.T) {
		lib := sample(t)
		writeMP3(t, filepath.Join(filepath.Dir(lib), "Artist", "Album", "Track.mp3"), "A")
		if code, _, stderr := run(t, "analyze", "-fill", "-without-beats", "-migrate", lib); code != 0 {
			t.Fatalf("exit %d, stderr %q", code, stderr)
		}
		latest, err := cdb.Minor()
		if err != nil {
			t.Fatal(err)
		}
		if got := version(t, lib); got != (format.Version{Major: cdb.Major, Minor: latest}).String() {
			t.Errorf("CDB %s, want the latest", got)
		}
		db, err := cdb.OpenReadOnly(t.Context(), lib)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var packed int
		if err := db.QueryRowContext(t.Context(), "SELECT count(data_packed) FROM waveforms").Scan(&packed); err != nil || packed == 0 {
			t.Errorf("%d packed waveforms, %v", packed, err)
		}
	})
	t.Run("json", func(t *testing.T) {
		if code, _, stderr := run(t, "analyze", "-json", "-migrate", sample(t)); code != 2 || !strings.Contains(stderr, "-json saves nothing") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
	})
	t.Run("shell-arg", func(t *testing.T) {
		for in, want := range map[string]string{"/a/b.cdb": "/a/b.cdb", "a b": "'a b'", "it's": `'it'\''s'`} {
			if got := shellArg(in); got != want {
				t.Errorf("shellArg(%q) = %s, want %s", in, got, want)
			}
		}
	})
}

func TestNotes(t *testing.T) {
	columns := []string{library.Tag, "go", "ml"}
	t.Run("differences", func(t *testing.T) {
		for _, tc := range []struct {
			bpm  []float64
			name string
			want string
		}{
			{bpm: []float64{128, 129, 130}, name: "drifting", want: "tag and ml differ"},
			{bpm: []float64{128, 128, 128}, name: "same", want: ""},
			{bpm: []float64{64, 128, 128}, name: "said-once", want: "tag is half of go"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := library.Comparison{Findings: map[string]library.Finding{}}
				for i, name := range columns {
					c.Findings[name] = library.Finding{BPM: tc.bpm[i]}
				}
				if got := strings.Join(notes(c, columns), "; "); got != tc.want {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		}
	})
}
