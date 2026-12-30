package library

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DEADBA5E/CDB/folder"
	cdb "github.com/DEADBA5E/CDB/v2"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/anlz"
	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

const (
	engine   = analyze.Backend("fake")
	envServe = "DEADBEA7_TEST_SERVE_LIBRARY_FAKE"
)

func TestMain(m *testing.M) {
	if os.Getenv(envServe) == "1" {
		plugin.Serve(fake{})
		return
	}
	os.Exit(m.Run())
}

type fake struct{ backend.Backend }

func (fake) Info(context.Context) (*backend.Info, error) {
	return &backend.Info{Name: string(engine), Stages: backend.AllStages, Version: "1.2.3"}, nil
}

func (fake) Analyze(_ context.Context, r *backend.Request) (*backend.Result, error) {
	b, err := os.ReadFile(r.Path)
	if err != nil {
		return nil, err
	}
	return &backend.Result{BPM: int32(len(b)) * 100}, nil
}

func result() *analyze.Result {
	pssi := (&phrase.Result{EndBeat: 32, Mood: 1, Phrases: []phrase.Phrase{{Beat: 1, Kind: 1}, {Aori: 1, Beat: 17, Kind: 5}}}).PSSI()
	w := (&waveform.Result{BandDetail: make([]byte, 9), Preview: make([]byte, 400)}).Tags()
	return &analyze.Result{
		BPM: 12600, Beats: []analyze.Beat{{BPM: 12600, Ms: 470, Num: 2, Us: 470748}}, Cues: []analyze.Cue{{InMsec: 1901, Kind: 5}},
		Key: &analyze.Key{Code: 4}, Loudness: &analyze.Loudness{Gain: 1.5, LUFS: -13.5, SamplePeak: 0.9}, Path: "a.flac",
		Tags: analyze.Tags{PSSI: pssi, PWAV: w["PWAV"], PWV7: w["PWV7"]},
	}
}

func TestSave(t *testing.T) {
	ctx := t.Context()
	db, err := cdb.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	track := cdb.Track{Bpm100: new(int64(6300)), FilePath: new("a.flac"), Key: new("1A"), Uuid: cdb.NewUUID()}
	old := cdb.Analysis{Provider: new("rekordbox"), Selected: 1, TrackUuid: track.Uuid, Uuid: cdb.NewUUID()}
	if err := cdb.Save(ctx, db, cdb.Library{Analyses: []cdb.Analysis{old}, Tracks: []cdb.Track{track}}); err != nil {
		t.Fatal(err)
	}
	if p, err := Pending(ctx, db, Provider, nil); err != nil || len(p) != 1 {
		t.Fatalf("pending %v, %v, want the track", p, err)
	}
	if err := Save(ctx, db, track.Uuid, result(), Source{Provider: Provider, Version: "1"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Use(ctx, db, Provider, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := cdb.Validate(ctx, db); err != nil {
		t.Fatal(err)
	}
	lib, err := cdb.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("selected", func(t *testing.T) {
		if len(lib.Analyses) != 2 || lib.Analyses[0].Selected != 0 || lib.Analyses[1].Selected != 1 {
			t.Errorf("analyses %+v, want only the new one selected", lib.Analyses)
		}
	})
	t.Run("track", func(t *testing.T) {
		if got := lib.Tracks[0]; *got.Bpm100 != 12600 || *got.Key != "3B" {
			t.Errorf("track bpm %d key %s, want 12600 3B", *got.Bpm100, *got.Key)
		}
	})
	t.Run("rows", func(t *testing.T) {
		if got := lib.BeatGrids[0].BeatsJson; got != "[[2,12600,470,470748]]" {
			t.Errorf("beats %s", got)
		}
		if c := lib.Cues[0]; *c.HotCue != 5 || *c.TimeMs != 1901 {
			t.Errorf("cue %+v", c)
		}
		if p := lib.Phrases[1]; *p.Kind != "chorus" || *p.BeatGrid != 17 || *p.Variant3 != 1 || *lib.Analyses[1].PhraseEndBeat != 32 {
			t.Errorf("phrase %+v", p)
		}
		if w := lib.Waveforms; len(w) != 2 || *w[0].EntryCount != 400 || *w[1].EntryCount != 3 || *w[1].Rate != 150 {
			t.Errorf("waveforms %+v", w)
		}
	})
	t.Run("files", func(t *testing.T) {
		kinds := map[string]string{}
		for _, f := range lib.AnalysisFiles {
			parsed, err := anlz.Parse(f.Data)
			if err != nil {
				t.Fatal(err)
			}
			for name := range parsed.Tags {
				kinds[name] = f.Kind
			}
			if !filepath.IsLocal(*f.Path) {
				t.Errorf("path %s", *f.Path)
			}
		}
		if kinds["PWAV"] != "DAT" || kinds["PSSI"] != "EXT" || kinds["PWV7"] != "2EX" {
			t.Errorf("tags by file %v", kinds)
		}
	})
	t.Run("done", func(t *testing.T) {
		if p, err := Pending(ctx, db, Provider, nil); err != nil || len(p) != 0 {
			t.Errorf("pending %v, %v, want none", p, err)
		}
	})
	load := func(t *testing.T) (map[string]cdb.Analysis, cdb.Library) {
		t.Helper()
		lib, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		by := map[string]cdb.Analysis{}
		for _, a := range lib.Analyses {
			by[cdbVersion(a)] = a
		}
		return by, lib
	}
	save := func(t *testing.T, bpm int32, version string) {
		t.Helper()
		r := result()
		r.BPM = bpm
		if err := Save(ctx, db, track.Uuid, r, Source{Provider: ProviderRekordbox, Version: version}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("alongside", func(t *testing.T) {
		save(t, 6300, "2")
		if by, lib := load(t); len(by) != 3 || by["1"].Selected != 1 || *lib.Tracks[0].Bpm100 != 12600 {
			t.Errorf("analyses %+v", by)
		}
	})
	t.Run("used", func(t *testing.T) {
		if used, without, err := Use(ctx, db, ProviderRekordbox, false, nil); err != nil || used != 1 || without != 0 {
			t.Fatalf("used %d, without %d, %v", used, without, err)
		}
		if by, lib := load(t); by["2"].Selected != 1 || *lib.Tracks[0].Bpm100 != 6300 {
			t.Errorf("analyses %+v", by)
		}
	})
	t.Run("replaced", func(t *testing.T) {
		save(t, 6400, "3")
		if by, lib := load(t); len(by) != 3 || by["3"].Selected != 1 || len(lib.BeatGrids) != 2 || *lib.Tracks[0].Bpm100 != 6400 {
			t.Errorf("analyses %+v", by)
		}
	})
	t.Run("imported", func(t *testing.T) {
		if used, _, err := Use(ctx, db, "", true, nil); err != nil || used != 1 {
			t.Fatalf("used %d, %v", used, err)
		}
		save(t, 6500, "4")
		if by, _ := load(t); by[""].Selected != 1 {
			t.Errorf("analyses %+v", by)
		}
	})
}

func cdbVersion(a cdb.Analysis) string {
	if a.Version == nil {
		return ""
	}
	return *a.Version
}

func TestPending(t *testing.T) {
	db, err := cdb.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	catalog := cdb.Catalog{Kind: "folder", Uuid: cdb.NewUUID()}
	lib := cdb.Library{Catalogs: []cdb.Catalog{catalog}}
	early := cdb.NewTime(time.Now().Add(-time.Hour))
	for _, path := range []string{"a.mp3", "gone.mp3", "sub/b.mp3", "sub2/c.mp3"} {
		tr := cdb.Track{FilePath: &path, Uuid: cdb.NewUUID()}
		row := cdb.CatalogTrack{CatalogUuid: catalog.Uuid, FilePath: &path, FileUri: new("file:///" + path), ObservedAt: &early, Provider: "file", TrackUuid: tr.Uuid, Uuid: cdb.NewUUID()}
		if path == "gone.mp3" {
			row.FileUri = nil
		}
		lib.CatalogTracks, lib.Tracks = append(lib.CatalogTracks, row), append(lib.Tracks, tr)
	}
	if err := cdb.Save(t.Context(), db, lib); err != nil {
		t.Fatal(err)
	}
	pending := func(t *testing.T, scopes ...string) string {
		t.Helper()
		tracks, err := Pending(t.Context(), db, Provider, scopes)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, tr := range tracks {
			paths = append(paths, tr.Path)
		}
		return strings.Join(paths, " ")
	}
	t.Run("missing-file", func(t *testing.T) {
		if got := pending(t); got != "a.mp3 sub/b.mp3 sub2/c.mp3" {
			t.Error(got)
		}
	})
	t.Run("scopes", func(t *testing.T) {
		if got := pending(t, "sub", "a.mp3"); got != "a.mp3 sub/b.mp3" {
			t.Error(got)
		}
	})
	t.Run("changed-file", func(t *testing.T) {
		if err := Save(t.Context(), db, lib.Tracks[0].Uuid, result(), Source{Provider: Provider, Version: "1"}); err != nil {
			t.Fatal(err)
		}
		if got := pending(t, "a.mp3"); got != "" {
			t.Error(got)
		}
		if _, err := db.ExecContext(t.Context(), "UPDATE catalog_tracks SET observed_at=? WHERE file_path='a.mp3'", cdb.NewTime(time.Now().Add(time.Hour))); err != nil {
			t.Fatal(err)
		}
		if got := pending(t, "a.mp3"); got != "a.mp3" {
			t.Error(got)
		}
	})
}

func TestAnalyze(t *testing.T) {
	t.Run("version 1 library", func(t *testing.T) {
		db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "v1.cdb"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.ExecContext(t.Context(), "PRAGMA user_version = 1"); err != nil {
			t.Fatal(err)
		}
		if err := Analyze(t.Context(), db, "", Options{}, nil); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("got %v, want a read-only error", err)
		}
		if _, _, err := Use(t.Context(), db, Provider, false, nil); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("use: got %v, want a read-only error", err)
		}
	})
	db, err := cdb.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tracks := []cdb.Track{{FilePath: new("../outside.flac"), Uuid: cdb.NewUUID()}, {FilePath: new("missing.flac"), Uuid: cdb.NewUUID()}}
	if err := cdb.Save(t.Context(), db, cdb.Library{Tracks: tracks}); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context, o Options) (failed []string, err error) {
		err = Analyze(ctx, db, t.TempDir(), o, func(o Outcome) {
			if o.Err != nil {
				failed = append(failed, o.Track.Path)
			}
		})
		return failed, err
	}
	t.Run("failures", func(t *testing.T) {
		if failed, err := run(t.Context(), Options{Jobs: 2}); err != nil || len(failed) != 2 {
			t.Errorf("failed %v, %v, want both tracks reported", failed, err)
		}
	})
	t.Run("up-to-date", func(t *testing.T) {
		if err := Save(t.Context(), db, tracks[1].Uuid, result(), Source{Provider: Provider, Version: "1"}); err != nil {
			t.Fatal(err)
		}
		if failed, err := run(t.Context(), Options{}); err != nil || strings.Join(failed, " ") != "../outside.flac" {
			t.Errorf("tried %v, %v, want only the track without an analysis", failed, err)
		}
		if failed, err := run(t.Context(), Options{Force: true}); err != nil || len(failed) != 2 {
			t.Errorf("forced: tried %v, %v, want both tracks", failed, err)
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if failed, err := run(ctx, Options{}); !errors.Is(err, context.Canceled) || len(failed) != 0 {
			t.Errorf("failed %v, %v, want only context.Canceled", failed, err)
		}
	})
	t.Run("unknown-backend", func(t *testing.T) {
		if _, err := run(t.Context(), Options{Analyze: analyze.Options{Backend: "no-such-backend"}}); err == nil {
			t.Error("no error")
		}
	})
}

func TestAnalyzeAndSave(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	plugins := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(plugins, plugin.Prefix+string(engine))); err != nil {
		t.Fatal(err)
	}
	t.Setenv(plugin.EnvPath, plugins)
	t.Setenv(envServe, "1")
	t.Cleanup(func() { _ = analyze.Close() })
	root := t.TempDir()
	db, err := cdb.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var lib cdb.Library
	for path, bpm := range map[string]int{"a.flac": 120, "sub/b.flac": 130} {
		file := filepath.Join(root, filepath.FromSlash(path))
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, make([]byte, bpm), 0o644)); err != nil {
			t.Fatal(err)
		}
		lib.Tracks = append(lib.Tracks, cdb.Track{FilePath: &path, Uuid: cdb.NewUUID()})
	}
	if err := cdb.Save(t.Context(), db, lib); err != nil {
		t.Fatal(err)
	}
	run := func(t *testing.T, ctx context.Context, force bool, done func()) int {
		t.Helper()
		var n int
		err := Analyze(ctx, db, root, Options{Analyze: analyze.Options{Backend: engine}, Force: force}, func(o Outcome) {
			if o.Err != nil {
				t.Errorf("%s: %v", o.Track.Path, o.Err)
			}
			n++
			done()
		})
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		return n
	}
	t.Run("interrupted", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		if n := run(t, ctx, false, cancel); n != 1 {
			t.Errorf("%d analyzed before the interruption, want 1", n)
		}
	})
	t.Run("continued", func(t *testing.T) {
		before := cdb.Now()
		if n := run(t, t.Context(), false, func() {}); n != 1 {
			t.Errorf("%d analyzed, want the one that was left", n)
		}
		got, err := cdb.Load(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		bpm := map[string]int64{}
		var last cdb.Time
		for _, a := range got.Analyses {
			bpm[*a.AudioPath] = *a.Bpm100
			if a.Selected != 1 || *a.Provider != "deadbea7-fake" || *a.Version != "1.2.3" {
				t.Errorf("analysis %+v", a)
			}
			if a.AnalyzedAt.After(last.Time) {
				last = *a.AnalyzedAt
			}
		}
		if len(bpm) != 2 || bpm["a.flac"] != 12000 || bpm["sub/b.flac"] != 13000 || last.Before(before.Time) {
			t.Errorf("saved %v, last at %v", bpm, last)
		}
	})
	t.Run("up-to-date", func(t *testing.T) {
		if n := run(t, t.Context(), false, func() {}); n != 0 {
			t.Errorf("%d analyzed again", n)
		}
	})
	t.Run("forced", func(t *testing.T) {
		if n := run(t, t.Context(), true, func() {}); n != 2 {
			t.Errorf("%d analyzed, want both", n)
		}
	})
}

func TestCompare(t *testing.T) {
	ctx := t.Context()
	db, err := cdb.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source := cdb.Catalog{Kind: folder.CatalogKind, Uuid: cdb.NewUUID()}
	track := cdb.Track{FilePath: new("b.flac"), Uuid: cdb.NewUUID()}
	copyAt := func(path string, bpm int64) cdb.CatalogTrack {
		return cdb.CatalogTrack{Bpm100: &bpm, CatalogUuid: source.Uuid, FilePath: &path, FileUri: new("file:///" + path), ObservedAt: new(cdb.Now()), Provider: folder.Provider, TrackUuid: track.Uuid, Uuid: cdb.NewUUID()}
	}
	imported := func(bpm int64) cdb.Analysis {
		return cdb.Analysis{Bpm100: &bpm, Provider: new(ProviderRekordbox), TrackUuid: track.Uuid, Uuid: cdb.NewUUID()}
	}
	if err := cdb.Save(ctx, db, cdb.Library{
		Analyses: []cdb.Analysis{imported(10000), imported(11000)}, CatalogTracks: []cdb.CatalogTrack{copyAt("a.flac", 12000), copyAt("b.flac", 13000), copyAt("c.flac", 14000)},
		Catalogs: []cdb.Catalog{source}, Tracks: []cdb.Track{track},
	}); err != nil {
		t.Fatal(err)
	}
	t.Run("copies", func(t *testing.T) {
		got, err := Compare(ctx, db, nil)
		if err != nil {
			t.Fatal(err)
		}
		if f := got[0].Findings; f[Tag].BPM != 130 || f[Imported].BPM != 110 {
			t.Errorf("findings %+v, want the track's own file and the newest import", f)
		}
	})
	t.Run("same-tempo-other-beats", func(t *testing.T) {
		ours, theirs := result(), result()
		theirs.Beats[0].Num++
		for provider, r := range map[string]*analyze.Result{Provider: ours, ProviderRekordbox: theirs} {
			if err := Save(ctx, db, track.Uuid, r, Source{Provider: provider, Version: "1"}); err != nil {
				t.Fatal(err)
			}
		}
		got, err := Compare(ctx, db, nil)
		if err != nil {
			t.Fatal(err)
		}
		if d := got[0].Findings["go"].Differences(got[0].Findings["rekordbox"]); len(d) != 1 || d[0] != "beats" {
			t.Errorf("differences %v, want beats", d)
		}
	})
	t.Run("packed-waveforms", func(t *testing.T) {
		r := result()
		r.Tags.PWV7 = (&waveform.Result{BandDetail: make([]byte, 300)}).Tags()["PWV7"]
		for _, provider := range []string{Provider, ProviderRekordbox} {
			if err := Save(ctx, db, track.Uuid, r, Source{Provider: provider, Version: "1"}); err != nil {
				t.Fatal(err)
			}
		}
		differences := func(t *testing.T) string {
			t.Helper()
			got, err := Compare(ctx, db, nil)
			if err != nil {
				t.Fatal(err)
			}
			return strings.Join(got[0].Findings["go"].Differences(got[0].Findings["rekordbox"]), " ")
		}
		unpack := func(t *testing.T, provider, kind string, change byte) {
			t.Helper()
			lib, err := cdb.Load(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			of := map[string]string{}
			for _, a := range lib.Analyses {
				if a.Version != nil {
					of[a.Uuid] = *a.Provider
				}
			}
			for _, w := range lib.Waveforms {
				if of[w.AnalysisUuid] != provider || *w.Kind != kind {
					continue
				}
				data, err := cdb.WaveformData(w)
				if err != nil {
					t.Fatal(err)
				}
				data[0] ^= change
				if _, err := db.ExecContext(ctx, "UPDATE waveforms SET data=?, data_packed=NULL WHERE analysis_uuid=? AND waveform_id=?", data, w.AnalysisUuid, w.WaveformID); err != nil {
					t.Fatal(err)
				}
			}
		}
		rows := func(t *testing.T) (packed, raw int) {
			t.Helper()
			if err := db.QueryRowContext(ctx, "SELECT count(data_packed), count(data) FROM waveforms").Scan(&packed, &raw); err != nil {
				t.Fatal(err)
			}
			return packed, raw
		}
		for _, c := range []struct {
			change         byte
			kind, name     string
			packed, raw    int
			provider, want string
		}{
			{name: "packed", packed: 4},
			{kind: "PWAV", name: "one raw row", packed: 3, provider: ProviderRekordbox, raw: 1},
			{kind: "PWV7", name: "raw against packed", packed: 2, provider: ProviderRekordbox, raw: 2},
			{change: 1, kind: "PWAV", name: "raw row that differs", packed: 2, provider: ProviderRekordbox, raw: 2, want: "waveforms"},
		} {
			t.Run(c.name, func(t *testing.T) {
				if c.provider != "" {
					unpack(t, c.provider, c.kind, c.change)
				}
				if packed, raw := rows(t); packed != c.packed || raw != c.raw {
					t.Fatalf("%d packed and %d raw rows, want %d and %d", packed, raw, c.packed, c.raw)
				}
				if got := differences(t); got != c.want {
					t.Errorf("differences %q, want %q", got, c.want)
				}
			})
		}
		for _, c := range []struct{ name, update string }{
			{name: "wrong entry count", update: "entry_count=entry_count+1 WHERE data_packed IS NOT NULL"},
			{name: "one corrupt row", update: "data_packed=x'00' WHERE data_packed IS NOT NULL AND kind='PWAV'"},
			{name: "every row corrupt alike", update: "data=NULL, data_packed=x'00'"},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, err := db.ExecContext(ctx, "UPDATE waveforms SET "+c.update); err != nil {
					t.Fatal(err)
				}
				if got := differences(t); got != "unreadable waveforms" {
					t.Errorf("differences %q, want unreadable waveforms", got)
				}
			})
		}
	})
	t.Run("changed-file", func(t *testing.T) {
		for _, provider := range []string{Provider, ProviderRekordbox} {
			if err := Save(ctx, db, track.Uuid, result(), Source{Provider: provider, Version: "1"}); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := Use(ctx, db, ProviderRekordbox, false, nil); err != nil {
			t.Fatal(err)
		}
		current := func() string {
			var p string
			if err := db.QueryRow("SELECT provider FROM analyses WHERE selected=1").Scan(&p); err != nil {
				t.Fatal(err)
			}
			return p
		}
		save := func() {
			if err := Save(ctx, db, track.Uuid, result(), Source{Provider: Provider, Version: "1"}); err != nil {
				t.Fatal(err)
			}
		}
		save()
		if got := current(); got != ProviderRekordbox {
			t.Errorf("current %s, want the one in use", got)
		}
		time.Sleep(2 * time.Millisecond)
		if _, err := db.Exec("UPDATE catalog_tracks SET observed_at=?", cdb.Now()); err != nil {
			t.Fatal(err)
		}
		if used, without, err := Use(ctx, db, ProviderRekordbox, false, nil); err != nil || used != 0 || without != 1 {
			t.Errorf("use an analysis of the old file: %d used, %d without, %v", used, without, err)
		}
		save()
		if got := current(); got != Provider {
			t.Errorf("current %s, want the only one of the changed file", got)
		}
		got, err := Compare(ctx, db, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, stale := got[0].Findings["rekordbox"]; stale || got[0].Findings["go"].BPM == 0 {
			t.Errorf("findings %+v, want none from before the file changed", got[0].Findings)
		}
	})
}
