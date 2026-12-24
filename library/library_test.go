package library

import (
	"context"
	"path/filepath"
	"testing"

	cdb "github.com/DEADBA5E/CDB"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/anlz"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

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
	if p, err := Pending(ctx, db, Provider); err != nil || len(p) != 1 {
		t.Fatalf("pending %v, %v, want the track", p, err)
	}
	if err := Save(ctx, db, track.Uuid, result(), Source{Provider: Provider, Version: "1"}, Options{Select: true}); err != nil {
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
		if p, err := Pending(ctx, db, Provider); err != nil || len(p) != 0 {
			t.Errorf("pending %v, %v, want none", p, err)
		}
	})
	t.Run("unselected", func(t *testing.T) {
		other := result()
		other.BPM = 6300
		if err := Save(ctx, db, track.Uuid, other, Source{Provider: ProviderRekordbox, Version: "2"}, Options{}); err != nil {
			t.Fatal(err)
		}
		lib, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if a := lib.Analyses; len(a) != 3 || a[1].Selected != 1 || a[2].Selected != 0 || *a[2].Provider != ProviderRekordbox || *lib.Tracks[0].Bpm100 != 12600 {
			t.Errorf("analyses %+v, track bpm %d", a, *lib.Tracks[0].Bpm100)
		}
	})
	t.Run("promoted", func(t *testing.T) {
		if err := Promote(ctx, db, ProviderRekordbox); err != nil {
			t.Fatal(err)
		}
		lib, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if a := lib.Analyses; a[0].Selected+a[1].Selected != 0 || a[2].Selected != 1 || *lib.Tracks[0].Bpm100 != 6300 {
			t.Errorf("analyses %+v, track bpm %d", a, *lib.Tracks[0].Bpm100)
		}
	})
	t.Run("again", func(t *testing.T) {
		newer := result()
		newer.BPM = 6400
		if err := Save(ctx, db, track.Uuid, newer, Source{Provider: ProviderRekordbox, Version: "3"}, Options{Again: true}); err != nil {
			t.Fatal(err)
		}
		lib, err := cdb.Load(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		if a := lib.Analyses; len(a) != 3 || a[1].Selected != 0 || a[2].Selected != 1 || *a[2].Version != "3" || len(lib.BeatGrids) != 2 || *lib.Tracks[0].Bpm100 != 6400 {
			t.Errorf("analyses %+v, %d grids, track bpm %d", a, len(lib.BeatGrids), *lib.Tracks[0].Bpm100)
		}
	})
}

func TestAnalyze(t *testing.T) {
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
