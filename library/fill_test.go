package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DEADBA5E/CDB/folder"
	cdb "github.com/DEADBA5E/CDB/v2"
	"github.com/cockroachdb/errors"
	mflac "github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/anlz"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

func partial() *analyze.Result {
	w := (&waveform.Result{BandDetail: make([]byte, 9), BandPreview: make([]byte, 3600), Preview: make([]byte, 400)}).Tags()
	r := &analyze.Result{Loudness: &analyze.Loudness{Gain: 2, LUFS: -16, SamplePeak: 0.5}, Path: "a.flac"}
	r.Tags.PWAV, r.Tags.PWV2, r.Tags.PWV3, r.Tags.PWV4 = w["PWAV"], w["PWV2"], w["PWV3"], w["PWV4"]
	r.Tags.PWV5, r.Tags.PWV6, r.Tags.PWV7, r.Tags.PWVC = w["PWV5"], w["PWV6"], w["PWV7"], w["PWVC"]
	return r
}

func fillOne(t *testing.T, db *sql.DB, track string, r *analyze.Result, src Source) {
	t.Helper()
	lib, err := ToCDB(track, r, src)
	if err != nil {
		t.Fatal(err)
	}
	if err := fill(t.Context(), db, lib, tagMap(r.Tags), src); err != nil {
		t.Fatal(err)
	}
	if err := cdb.Validate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
}

// ! entries is a waveform's bytes, whether its row holds them packed or not.
func entries(t *testing.T, w cdb.Waveform) []byte {
	t.Helper()
	data, err := cdb.WaveformData(w)
	if err != nil || w.EntryCount == nil || w.EntryBytes == nil || int64(len(data)) != *w.EntryBytes**w.EntryCount {
		t.Fatalf("waveform %d: %d bytes, %v", w.WaveformID, len(data), err)
	}
	return data
}

func missing(t *testing.T, db *sql.DB, beats bool) []string {
	t.Helper()
	tracks, err := Missing(t.Context(), db, beats, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, tr := range tracks {
		out = append(out, tr.Path)
	}
	return out
}

func TestFill(t *testing.T) {
	ctx := t.Context()
	db, err := cdb.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := cdb.Track{FilePath: new("a.flac"), Uuid: cdb.NewUUID()}
	b := cdb.Track{Bpm100: new(int64(9000)), FilePath: new("b.flac"), Uuid: cdb.NewUUID()}
	imported := cdb.Analysis{Provider: new("rekordbox"), Selected: 1, TrackUuid: b.Uuid, Uuid: cdb.NewUUID()}
	if err := cdb.Save(ctx, db, cdb.Library{Analyses: []cdb.Analysis{imported}, Tracks: []cdb.Track{a, b}}); err != nil {
		t.Fatal(err)
	}
	without := Source{Provider: Provider, Version: "1 without beats"}
	t.Run("without-beats", func(t *testing.T) {
		if got := missing(t, db, false); !slices.Equal(got, []string{"a.flac", "b.flac"}) {
			t.Fatalf("missing %v, want both tracks", got)
		}
		fillOne(t, db, a.Uuid, partial(), without)
		fillOne(t, db, b.Uuid, partial(), without)
		lib, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if len(lib.Analyses) != 3 || len(lib.BeatGrids) != 0 || len(lib.AnalysisFiles) != 0 || len(lib.Waveforms) != 14 {
			t.Fatalf("%d analyses, %d grids, %d files, %d waveforms; want 3, 0, 0, 14", len(lib.Analyses), len(lib.BeatGrids), len(lib.AnalysisFiles), len(lib.Waveforms))
		}
		for _, an := range lib.Analyses {
			want := int64(0)
			if an.TrackUuid == a.Uuid || an.Uuid == imported.Uuid {
				want = 1
			}
			if an.Selected != want {
				t.Errorf("analysis %s of %s selected %d, want %d: only a track without one gets a current analysis", *an.Provider, an.TrackUuid, an.Selected, want)
			}
		}
	})
	t.Run("second-run", func(t *testing.T) {
		if got := missing(t, db, false); len(got) != 0 {
			t.Errorf("missing %v, want none", got)
		}
		if got := missing(t, db, true); !slices.Equal(got, []string{"a.flac", "b.flac"}) {
			t.Errorf("missing with beats %v, want both tracks", got)
		}
		if p, err := Pending(ctx, db, Provider, nil); err != nil || len(p) != 2 {
			t.Errorf("pending %v, %v, want both: an analysis without beats is not done", p, err)
		}
	})
	before, err := cdb.Load(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("completed", func(t *testing.T) {
		full := result()
		full.Loudness.LUFS = -9
		full.Tags.PWAV = append([]byte(nil), full.Tags.PWAV...)
		full.Tags.PWAV[len(full.Tags.PWAV)-1] = 7
		full.Tags.PQTZ = []byte{1}
		fillOne(t, db, a.Uuid, full, Source{Provider: Provider, Version: "2"})
		after, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.Analyses) != 3 {
			t.Fatalf("%d analyses, want the same 3", len(after.Analyses))
		}
		i := slices.IndexFunc(after.Analyses, func(an cdb.Analysis) bool { return an.TrackUuid == a.Uuid })
		got, was := after.Analyses[i], before.Analyses[i]
		if got.Uuid != was.Uuid || *got.Lufs != -16 || *got.Bpm100 != 12600 || *got.Key != "3B" || *got.PhraseEndBeat != 32 || *got.Version != "2" || got.Selected != 1 {
			t.Errorf("analysis %+v: want the same row, its loudness kept, tempo, key and phrases added, version 2", got)
		}
		if len(after.BeatGrids) != 1 || len(after.Cues) != 1 || len(after.Phrases) != 2 || len(after.AnalysisFiles) == 0 {
			t.Errorf("%d grids, %d cues, %d phrases, %d files; want 1, 1, 2 and some", len(after.BeatGrids), len(after.Cues), len(after.Phrases), len(after.AnalysisFiles))
		}
		if !slices.EqualFunc(after.Waveforms, before.Waveforms, func(x, y cdb.Waveform) bool {
			return x.AnalysisUuid == y.AnalysisUuid && x.WaveformID == y.WaveformID && bytes.Equal(entries(t, x), entries(t, y))
		}) {
			t.Error("waveforms changed, want them kept")
		}
		if tr := after.Tracks[slices.IndexFunc(after.Tracks, func(tr cdb.Track) bool { return tr.Uuid == a.Uuid })]; tr.Bpm100 == nil || *tr.Bpm100 != 12600 {
			t.Errorf("track tempo %v, want the analysis's where it had none", tr.Bpm100)
		}
	})
	t.Run("anlz-tags", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, "DELETE FROM waveforms WHERE analysis_uuid=(SELECT uuid FROM analyses WHERE track_uuid=?) AND kind='PWV6'", a.Uuid); err != nil {
			t.Fatal(err)
		}
		file := func(t *testing.T) cdb.AnalysisFile {
			t.Helper()
			lib, err := cdb.Load(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(lib.AnalysisFiles, func(f cdb.AnalysisFile) bool { return f.Kind == "2EX" })
			if i < 0 {
				t.Fatal("no 2EX file")
			}
			return lib.AnalysisFiles[i]
		}
		was := file(t)
		full, more := result(), partial()
		full.Tags.PQTZ, full.Tags.PWV6, full.Tags.PWVC = []byte{1}, more.Tags.PWV6, more.Tags.PWVC
		full.Tags.PWV7 = append([]byte(nil), full.Tags.PWV7...)
		full.Tags.PWV7[len(full.Tags.PWV7)-1] = 9
		fillOne(t, db, a.Uuid, full, Source{Provider: Provider, Version: "2"})
		got := file(t)
		old, err := anlz.Parse(was.Data)
		if err != nil {
			t.Fatal(err)
		}
		f, err := anlz.Parse(got.Data)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(got.Data)
		if !bytes.Equal(f.Tags["PWV6"], full.Tags.PWV6) || !bytes.Equal(f.Tags["PWVC"], full.Tags.PWVC) || !bytes.Equal(f.Tags["PWV7"], old.Tags["PWV7"]) || *got.Sha256 != hex.EncodeToString(sum[:]) {
			t.Errorf("2EX tags %v: want PWV6 and PWVC added, the PWV7 it had kept, and its checksum updated", slices.Sorted(maps.Keys(f.Tags)))
		}
	})
	t.Run("anlz-tags-without-beats", func(t *testing.T) {
		files := func(t *testing.T) map[string]map[string][]byte {
			t.Helper()
			lib, err := cdb.Load(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			out := map[string]map[string][]byte{}
			for _, f := range lib.AnalysisFiles {
				p, err := anlz.Parse(f.Data)
				if err != nil {
					t.Fatal(err)
				}
				if sum := sha256.Sum256(f.Data); *f.Sha256 != hex.EncodeToString(sum[:]) || *f.Path != anlz.DevicePath(a.Uuid, f.Kind) {
					t.Errorf("%s: checksum %s, path %s: want its own", f.Kind, *f.Sha256, *f.Path)
				}
				out[f.Kind] = p.Tags
			}
			return out
		}
		was := files(t)
		wave, more := partial(), partial()
		wave.Tags.PWV7 = append([]byte(nil), wave.Tags.PWV7...)
		wave.Tags.PWV7[len(wave.Tags.PWV7)-1] = 8
		for _, tc := range []struct {
			args []any
			lose string
			name string
		}{
			{args: []any{anlz.Files(map[string][]byte{"PWV7": was["2EX"]["PWV7"]})["2EX"], a.Uuid}, lose: "UPDATE analysis_files SET data=? WHERE kind='2EX' AND analysis_uuid=(SELECT uuid FROM analyses WHERE track_uuid=?)", name: "tag"},
			{args: []any{a.Uuid}, lose: "DELETE FROM analysis_files WHERE kind='2EX' AND analysis_uuid=(SELECT uuid FROM analyses WHERE track_uuid=?)", name: "file"},
		} {
			if _, err := db.ExecContext(ctx, tc.lose, tc.args...); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "DELETE FROM waveforms WHERE kind='PWV6' AND analysis_uuid=(SELECT uuid FROM analyses WHERE track_uuid=?)", a.Uuid); err != nil {
				t.Fatal(err)
			}
			fillOne(t, db, a.Uuid, wave, without)
			got := files(t)
			seven := was["2EX"]["PWV7"]
			if tc.name == "file" {
				seven = wave.Tags.PWV7
			}
			if !bytes.Equal(got["2EX"]["PWV6"], more.Tags.PWV6) || !bytes.Equal(got["2EX"]["PWVC"], more.Tags.PWVC) || !bytes.Equal(got["2EX"]["PWV7"], seven) {
				t.Errorf("lost %s: 2EX tags %v, want the waveforms back in it", tc.name, slices.Sorted(maps.Keys(got["2EX"])))
			}
			if len(got["DAT"]["PWAV"]) == 0 || !bytes.Equal(got["DAT"]["PWAV"], was["DAT"]["PWAV"]) {
				t.Errorf("lost %s: DAT's PWAV changed, want it kept", tc.name)
			}
			if left := missing(t, db, true); !slices.Equal(left, []string{"b.flac"}) {
				t.Errorf("lost %s: missing with beats %v, want b", tc.name, left)
			}
		}
	})
	t.Run("other-tracks", func(t *testing.T) {
		after, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(after.Tracks, func(tr cdb.Track) bool { return tr.Uuid == b.Uuid })
		if *after.Tracks[i].Bpm100 != 9000 || after.Tracks[i].Key != nil {
			t.Errorf("track b %+v, want it untouched", after.Tracks[i])
		}
		if got := missing(t, db, true); !slices.Equal(got, []string{"b.flac"}) {
			t.Errorf("missing with beats %v, want b", got)
		}
	})
	t.Run("missing-waveform", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, "DELETE FROM waveforms WHERE analysis_uuid=(SELECT uuid FROM analyses WHERE track_uuid=? AND provider=?) AND kind='PWV6'", b.Uuid, Provider); err != nil {
			t.Fatal(err)
		}
		if got := missing(t, db, false); !slices.Equal(got, []string{"b.flac"}) {
			t.Fatalf("missing %v, want b", got)
		}
		fillOne(t, db, b.Uuid, partial(), without)
		var ids []int64
		rows, err := db.QueryContext(ctx, "SELECT waveform_id FROM waveforms w JOIN analyses a ON a.uuid=w.analysis_uuid WHERE a.track_uuid=? ORDER BY waveform_id", b.Uuid)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		if !slices.Equal(ids, []int64{0, 1, 2, 3, 4, 6, 7}) {
			t.Errorf("waveform ids %v, want the PWV6 added after the others", ids)
		}
	})
}

func encodeFLAC(t *testing.T, path string, seconds float64, hz float64) {
	t.Helper()
	const rate = 44100
	n := int(seconds * rate)
	ch := make([]int32, n)
	for i := range ch {
		ch[i] = int32(12000 * math.Sin(2*math.Pi*hz*float64(i)/rate))
	}
	var b bytes.Buffer
	info := &meta.StreamInfo{BitsPerSample: 16, BlockSizeMax: 4096, BlockSizeMin: 4096, NChannels: 2, NSamples: uint64(n), SampleRate: rate}
	enc, err := mflac.NewEncoder(&b, info)
	if err != nil {
		t.Fatal(err)
	}
	for num, start := 0, 0; start < n; num, start = num+1, start+4096 {
		end := min(start+4096, n)
		f := &frame.Frame{Header: frame.Header{BitsPerSample: 16, BlockSize: uint16(end - start), Channels: frame.ChannelsLR, HasFixedBlockSize: true, Num: uint64(num), SampleRate: rate}}
		for range 2 {
			f.Subframes = append(f.Subframes, &frame.Subframe{NSamples: end - start, Samples: ch[start:end], SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}})
		}
		if err := enc.WriteFrame(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnalyzeWithoutBeats(t *testing.T) {
	root := t.TempDir()
	names := []string{"a.flac", "b.flac", "c.flac", "d.flac"}
	tracks := make([]cdb.Track, len(names))
	for i, name := range names {
		encodeFLAC(t, filepath.Join(root, name), 0.5, 220*float64(i+1))
		tracks[i] = cdb.Track{FilePath: new(name), Uuid: cdb.NewUUID()}
	}
	path := filepath.Join(root, "main.cdb")
	db, err := cdb.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := cdb.Save(t.Context(), db, cdb.Library{Tracks: tracks}); err != nil {
		t.Fatal(err)
	}
	o := Options{Analyze: analyze.Options{NoBeats: true}, Fill: true, Jobs: 2}
	run := func(ctx context.Context, each func(Outcome)) (done []string, err error) {
		err = Analyze(ctx, db, root, o, func(r Outcome) {
			if r.Err != nil {
				t.Errorf("%s: %v", r.Track.Path, r.Err)
			}
			done = append(done, r.Track.Path)
			each(r)
		})
		return done, err
	}
	t.Run("killed", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		done, err := run(ctx, func(Outcome) {
			reader, err := cdb.OpenReadOnly(t.Context(), path)
			if err != nil {
				t.Fatalf("open while analyzing: %v", err)
			}
			defer reader.Close()
			var n int
			if err := reader.QueryRowContext(t.Context(), "SELECT count(*) FROM waveforms WHERE kind='PWV6'").Scan(&n); err != nil || n == 0 {
				t.Errorf("%d overviews, %v, want the saved ones readable at once", n, err)
			}
			cancel()
		})
		if err == nil || len(done) == 0 || len(done) == len(names) {
			t.Fatalf("done %v, %v, want a cancelled run that saved some tracks", done, err)
		}
		if err := cdb.Validate(t.Context(), db); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("resumed", func(t *testing.T) {
		left := missing(t, db, false)
		stop := make(chan struct{})
		var reads int
		var readErr error
		var wg sync.WaitGroup
		wg.Go(func() {
			for readErr == nil {
				select {
				case <-stop:
					return
				default:
				}
				readErr = readWhileWriting(t.Context(), path)
				reads++
			}
		})
		done, err := run(t.Context(), func(Outcome) {})
		close(stop)
		wg.Wait()
		if readErr != nil || reads == 0 {
			t.Errorf("%d reads while analyzing, then %v", reads, readErr)
		}
		slices.Sort(done)
		if err != nil || !slices.Equal(done, left) {
			t.Fatalf("done %v, %v, want the tracks the killed run left: %v", done, err, left)
		}
		var analyses, grids, overviews int
		if err := db.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM analyses WHERE selected=1 AND lufs IS NOT NULL), (SELECT count(*) FROM beats), (SELECT count(*) FROM waveforms WHERE kind='PWV6' AND entry_count=1200)").Scan(&analyses, &grids, &overviews); err != nil {
			t.Fatal(err)
		}
		if analyses != len(names) || grids != 0 || overviews != len(names) {
			t.Errorf("%d current analyses with loudness, %d grids, %d overviews; want %d, 0, %d", analyses, grids, overviews, len(names), len(names))
		}
	})
	t.Run("again", func(t *testing.T) {
		if done, err := run(t.Context(), func(Outcome) {}); err != nil || len(done) != 0 {
			t.Errorf("done %v, %v, want nothing to do", done, err)
		}
	})
}

func readWhileWriting(ctx context.Context, path string) error {
	db, err := cdb.OpenReadOnly(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = cdb.New(db).ListSelectedWaveforms(ctx, new("PWV6"))
	return err
}

func TestAnalyzeCrash(t *testing.T) {
	db, err := cdb.OpenMemory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	names := []string{"a.flac", "b.flac", "c.flac"}
	tracks := make([]cdb.Track, len(names))
	for i, name := range names {
		tracks[i] = cdb.Track{FilePath: new(name), Uuid: cdb.NewUUID()}
	}
	if err := cdb.Save(t.Context(), db, cdb.Library{Tracks: tracks}); err != nil {
		t.Fatal(err)
	}
	defer func(f func(context.Context, string, analyze.Options) (*analyze.Result, error)) { analyzeFile = f }(analyzeFile)
	analyzeFile = func(_ context.Context, path string, _ analyze.Options) (*analyze.Result, error) {
		switch filepath.Base(path) {
		case "b.flac":
			var s []int
			_ = s[len(path)]
		case "c.flac":
			return nil, errors.Wrap(errors.Mark(errors.New("panic: in a stage"), pipeline.ErrCrash), "waveform")
		}
		return partial(), nil
	}
	t.Run("panic", func(t *testing.T) {
		root := t.TempDir()
		failed := map[string]error{}
		var done int
		err = Analyze(t.Context(), db, root, Options{Analyze: analyze.Options{NoBeats: true}, Fill: true, Jobs: 2}, func(r Outcome) {
			done++
			if r.Err != nil {
				failed[r.Track.Path] = r.Err
			}
		})
		if err != nil || done != len(names) || len(failed) != 2 {
			t.Fatalf("%d done, failed %v, %v; want every track reported and two crashes", done, failed, err)
		}
		for name, panicked := range map[string]string{"b.flac": "index out of range", "c.flac": "waveform: panic: in a stage"} {
			crash := failed[name]
			if !errors.Is(crash, ErrCrash) || !strings.Contains(crash.Error(), "crash analyzing "+filepath.Join(root, name)) || !strings.Contains(crash.Error(), panicked) {
				t.Errorf("%s: %v, want a crash with the file's path and the panic", name, crash)
			}
		}
		if left := missing(t, db, false); !slices.Equal(left, []string{"b.flac", "c.flac"}) {
			t.Errorf("missing %v, want only the crashed tracks", left)
		}
	})
}

func TestFillFile(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "a.flac")
	encodeFLAC(t, file, 0.5, 220)
	db, err := cdb.Open(t.Context(), filepath.Join(root, "main.cdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	o := Options{Analyze: analyze.Options{NoBeats: true}, Fill: true}
	run := func(t *testing.T) {
		t.Helper()
		if _, err := folder.Sync(t.Context(), db, root); err != nil {
			t.Fatal(err)
		}
		if err := Analyze(t.Context(), db, root, o, func(r Outcome) {
			if r.Err != nil {
				t.Errorf("%s: %v", r.Track.Path, r.Err)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("replaced", func(t *testing.T) {
		run(t)
		time.Sleep(2 * time.Millisecond)
		encodeFLAC(t, file, 0.5, 880)
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(file, later, later); err != nil {
			t.Fatal(err)
		}
		run(t)
		want, err := analyze.File(t.Context(), file, o.Analyze)
		if err != nil {
			t.Fatal(err)
		}
		lib, err := cdb.Load(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		if len(lib.Analyses) != 1 || lib.Analyses[0].Selected != 1 {
			t.Fatalf("analyses %+v, want only the new one, current", lib.Analyses)
		}
		waves, err := waveforms(lib.Analyses[0].Uuid, Provider, tagMap(want.Tags))
		if err != nil {
			t.Fatal(err)
		}
		if len(waves) == 0 || !slices.EqualFunc(lib.Waveforms, waves, func(x, y cdb.Waveform) bool { return *x.Kind == *y.Kind && bytes.Equal(entries(t, x), entries(t, y)) }) {
			t.Error("waveforms differ from the changed file's")
		}
	})
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestFillTempo(t *testing.T) {
	defer func(f func(context.Context, string, analyze.Options) (*analyze.Result, error)) { analyzeFile = f }(analyzeFile)
	slower := result()
	slower.BPM, slower.Key = 9000, &analyze.Key{Code: 5}
	slowerKey, _ := cdb.KeyFromRekordboxCode(5)
	t.Run("changed-file", func(t *testing.T) {
		for _, tc := range []struct {
			key   *string
			name  string
			next  *analyze.Result
			own   bool
			tempo *int64
		}{
			{key: &slowerKey, name: "replaced", next: slower, tempo: new(int64(9000))},
			{name: "without-beats", next: partial()},
			{key: new("1A"), name: "own", next: slower, own: true, tempo: new(int64(6300))},
		} {
			func() {
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				file := filepath.Join(root, "a.flac")
				encodeFLAC(t, file, 0.1, 220)
				db, err := cdb.Open(t.Context(), filepath.Join(root, "main.cdb"))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				run := func(r *analyze.Result) {
					t.Helper()
					if _, err := folder.Sync(t.Context(), db, root); err != nil {
						t.Fatal(err)
					}
					analyzeFile = func(context.Context, string, analyze.Options) (*analyze.Result, error) { return r, nil }
					if err := Analyze(t.Context(), db, root, Options{Analyze: analyze.Options{NoBeats: true}, Fill: true}, func(o Outcome) {
						if o.Err != nil {
							t.Error(o.Err)
						}
					}); err != nil {
						t.Fatal(err)
					}
				}
				run(result())
				if tc.own {
					if _, err := db.ExecContext(t.Context(), `UPDATE tracks SET bpm_100=6300, "key"='1A'`); err != nil {
						t.Fatal(err)
					}
				}
				time.Sleep(2 * time.Millisecond)
				later := time.Now().Add(time.Hour)
				if err := os.Chtimes(file, later, later); err != nil {
					t.Fatal(err)
				}
				run(tc.next)
				lib, err := cdb.Load(t.Context(), db)
				if err != nil {
					t.Fatal(err)
				}
				if len(lib.Analyses) != 1 {
					t.Fatalf("%s: %d analyses, want the changed file's only", tc.name, len(lib.Analyses))
				}
				if tr := lib.Tracks[0]; !reflect.DeepEqual(tr.Bpm100, tc.tempo) || !reflect.DeepEqual(tr.Key, tc.key) {
					t.Errorf("%s: tempo %v and key %v, want %v and %v", tc.name, deref(tr.Bpm100), deref(tr.Key), deref(tc.tempo), deref(tc.key))
				}
			}()
		}
	})
}
