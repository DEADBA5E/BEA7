package analyze_test

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/backendtest"
	"github.com/DEADBA5E/DEADBEA7/engines/rekordbox"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

func sample() *analyze.Result {
	return &analyze.Result{
		BPM:      9200,
		Beats:    []analyze.Beat{{BPM: 9200, Ms: 423, Num: 3, Us: 423582}, {BPM: 9200, Ms: 1075, Num: 4, Us: 1075799}},
		Cues:     []analyze.Cue{{InFrame: 259, InMpegAbs: 20309, InMpegFrame: 129, InMsec: 1727, Kind: 1}},
		Key:      &analyze.Key{Code: 19, Name: "Em"},
		Loudness: &analyze.Loudness{AutoGainDB: 1.5, Gain: 1.1885022, LUFS: -11.5, Peak: 0.96875, SamplePeak: 0.96875},
		Path:     "track.mp3",
		Phrase:   &analyze.Phrase{EndBeat: 201, Entries: []analyze.PhraseEntry{{Beat: 1, Kind: 1}}, Mood: 2},
		Tags: analyze.Tags{PQT2: []byte("PQT2"), PQTZ: []byte("PQTZ"), PSSI: []byte("PSSI"), PWAV: []byte("PWAV"),
			PWV2: []byte("PWV2"), PWV3: []byte("PWV3"), PWV4: []byte("PWV4"), PWV5: []byte("PWV5"), PWV6: []byte("PWV6"), PWV7: []byte("PWV7"),
			PWVC: []byte("PWVC")},
	}
}

func TestJSON(t *testing.T) {
	t.Run("output", func(t *testing.T) {
		for name, tc := range map[string]struct {
			r    *analyze.Result
			want string
		}{
			"full":      {sample(), `{"bpm":92,"beats":[[3,9200,423,423582],[4,9200,1075,1075799]],"cues":[{"InFrame":259,"InMpegAbs":20309,"InMpegFrame":129,"InMsec":1727,"Kind":1}],"key":{"code":19,"name":"Em"},"loudness":{"auto_gain_db":1.5,"gain":1.1885022,"lufs":-11.5,"peak":0.96875,"sample_peak":0.96875},"pqt2":"UFFUMg==","pqtz":"UFFUWg==","pssi":"UFNTSQ==","pwav":"UFdBVg==","pwv2":"UFdWMg==","pwv3":"UFdWMw==","pwv4":"UFdWNA==","pwv5":"UFdWNQ==","pwv6":"UFdWNg==","pwv7":"UFdWNw==","pwvc":"UFdWQw==","path":"track.mp3","phrase":{"end_beat":201,"entries":[{"beat":1,"kind":1}],"mood":2}}`},
			"grid-only": {&analyze.Result{BPM: 12584, Beats: []analyze.Beat{}, Path: "a.flac"}, `{"bpm":125.84,"beats":[],"path":"a.flac"}`},
		} {
			t.Run(name, func(t *testing.T) {
				b, err := json.Marshal(tc.r)
				if err != nil {
					t.Fatal(err)
				}
				if string(b) != tc.want {
					t.Errorf("got  %s\nwant %s", b, tc.want)
				}
			})
		}
	})
	t.Run("schema", func(t *testing.T) {
		b, err := analyze.Schema()
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(sample())
		var m map[string]any
		if err := json.Unmarshal(out, &m); err != nil {
			t.Fatal(err)
		}
		if got, want := slices.Sorted(maps.Keys(m)), slices.Sorted(maps.Keys(s.Properties)); !slices.Equal(got, want) {
			t.Errorf("output fields %v, schema properties %v", got, want)
		}
		if want := []string{"beats", "bpm", "path"}; !slices.Equal(slices.Sorted(slices.Values(s.Required)), want) {
			t.Errorf("required %v, want %v", s.Required, want)
		}
	})
}

func TestCompare(t *testing.T) {
	t.Run("fields", func(t *testing.T) {
		for name, tc := range map[string]struct {
			edit func(*analyze.Result)
			want []string
		}{
			"beat":      {func(r *analyze.Result) { r.Beats[1].Us++ }, []string{"beats"}},
			"bpm":       {func(r *analyze.Result) { r.BPM++ }, []string{"bpm"}},
			"cue":       {func(r *analyze.Result) { r.Cues[0].InMpegAbs = 0 }, []string{"cues"}},
			"key":       {func(r *analyze.Result) { r.Key.Code = 7 }, []string{"key"}},
			"loudness":  {func(r *analyze.Result) { r.Loudness.Gain = 1 }, []string{"loudness"}},
			"mood":      {func(r *analyze.Result) { r.Phrase.Mood = 3 }, []string{"phrase"}},
			"no-key":    {func(r *analyze.Result) { r.Key = nil }, []string{"key"}},
			"no-phrase": {func(r *analyze.Result) { r.Phrase, r.Tags.PSSI = nil, nil }, []string{"phrase", "pssi"}},
			"same":      {func(*analyze.Result) {}, nil},
			"tags":      {func(r *analyze.Result) { r.Tags.PQTZ, r.Tags.PQT2 = nil, nil }, []string{"pqt2", "pqtz"}},
			"waveform":  {func(r *analyze.Result) { r.Tags.PWV3 = nil }, []string{"pwv3"}},
		} {
			t.Run(name, func(t *testing.T) {
				b := sample()
				tc.edit(b)
				var got []string
				for k, ok := range analyze.Compare(sample(), b) {
					if !ok {
						got = append(got, k)
					}
				}
				if slices.Sort(got); !slices.Equal(got, tc.want) {
					t.Errorf("differing fields %v, want %v", got, tc.want)
				}
			})
		}
	})
}

func TestFile(t *testing.T) {
	t.Run("backend", func(t *testing.T) {
		if _, err := analyze.File(context.Background(), "track.mp3", analyze.Options{Backend: "tensorflow"}); !errors.Is(err, analyze.ErrBackend) {
			t.Errorf("error %v, want ErrBackend", err)
		}
	})
}

func needAssets(t *testing.T) {
	t.Helper()
	if _, err := assets.Open(); err != nil {
		t.Skip(err)
	}
}

func needRekordbox(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("the rekordbox backend runs only on macOS arm64")
	}
	if _, err := os.Stat(rekordbox.DefaultApp); err != nil && os.Getenv(rekordbox.EnvApp) == "" {
		t.Skipf("no rekordbox install (set %s): %v", rekordbox.EnvApp, err)
	}
	if _, err := rekordbox.Default(context.Background()); errors.Is(err, rekordbox.ErrVersion) {
		t.Skip(err)
	} else if err != nil {
		t.Fatal(err)
	}
	backendtest.Plugins(t)
}

func TestMain(m *testing.M) {
	code := m.Run()
	analyze.Close()
	os.Exit(code)
}

func checkGolden(t *testing.T, r *analyze.Result, g golden.Track) {
	t.Helper()
	if r.BPM != g.BPM {
		t.Errorf("BPM %d, rekordbox %d", r.BPM, g.BPM)
	}
	if !bytes.Equal(r.Tags.PQTZ, g.Tag("PQTZ")) {
		t.Errorf("beat grid (%d beats) differs from rekordbox's PQTZ", len(r.Beats))
	}
	if !bytes.Equal(r.Tags.PQT2, g.Tag("PQT2")) {
		t.Error("PQT2 differs from rekordbox's")
	}
	if r.Key == nil || r.Key.Name != g.Key {
		t.Errorf("key %v, rekordbox %s", r.Key, g.Key)
	}
	if !bytes.Equal(golden.MaskPSSI(r.Tags.PSSI), golden.MaskPSSI(g.Tag("PSSI"))) {
		t.Errorf("PSSI (%d bytes) differs from rekordbox's (%d)", len(r.Tags.PSSI), len(g.Tag("PSSI")))
	}
	want := make([]analyze.Cue, len(g.Cues))
	for i, c := range g.Cues {
		want[i] = analyze.Cue(c)
	}
	if !slices.Equal(r.Cues, want) {
		t.Errorf("cues %v, rekordbox %v", r.Cues, want)
	}
	w, _ := golden.WiredWave(g.ID)
	for name, tag := range map[string][]byte{"PWAV": r.Tags.PWAV, "PWV2": r.Tags.PWV2, "PWV3": r.Tags.PWV3, "PWV4": r.Tags.PWV4,
		"PWV5": r.Tags.PWV5, "PWV6": r.Tags.PWV6, "PWV7": r.Tags.PWV7, "PWVC": r.Tags.PWVC} {
		if golden.Digest(tag) != w.Tags[name] {
			t.Errorf("%s (%d bytes) differs from rekordbox's", name, len(tag))
		}
	}
	l, wl := r.Loudness, w.Loudness
	if l == nil || l.LUFS != wl.LUFS || l.SamplePeak != wl.SamplePeak || l.AutoGainDB != wl.AutoGainDB || float64(l.Gain) != wl.Gain ||
		float64(l.Peak) != wl.Peak {
		t.Errorf("loudness %+v, rekordbox %+v", l, wl)
	}
}

type results struct {
	m  map[string]*analyze.Result
	mu sync.Mutex
}

func (rs *results) put(id string, r *analyze.Result) {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	rs.m[id] = r
}

func (rs *results) get(id string) *analyze.Result {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.m[id]
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes the 16 Wired CD tracks with each backend")
	}
	needAssets(t)
	dir := fixture.Wired(t)
	byBackend := map[analyze.Backend]*results{analyze.Go: {m: map[string]*analyze.Result{}}, analyze.Rekordbox: {m: map[string]*analyze.Result{}}}
	t.Run("go", func(t *testing.T) { wiredBackend(t, dir, analyze.Go, byBackend[analyze.Go]) })
	t.Run("rekordbox", func(t *testing.T) {
		needRekordbox(t)
		wiredBackend(t, dir, analyze.Rekordbox, byBackend[analyze.Rekordbox])
	})
	t.Run("compare", func(t *testing.T) {
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				a, b := byBackend[analyze.Go].get(id), byBackend[analyze.Rekordbox].get(id)
				if a == nil || b == nil {
					t.Skip("needs both backends' results")
				}
				for k, ok := range analyze.Compare(a, b) {
					if !ok {
						t.Errorf("%s differs between the go and rekordbox backends", k)
					}
				}
			})
		}
	})
}

func wiredBackend(t *testing.T, dir string, b analyze.Backend, rs *results) {
	for _, id := range []string{
		"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
		"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
	} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			g, _ := golden.WiredTrack(id)
			r, err := analyze.File(context.Background(), filepath.Join(dir, g.File), analyze.Options{Backend: b})
			if err != nil {
				t.Fatal(err)
			}
			rs.put(id, r)
			checkGolden(t, r, g)
		})
	}
}

func TestOptions(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes a whole track with each backend")
	}
	needAssets(t)
	g, _ := golden.WiredTrack("230060979")
	path := fixture.WiredPath(t, g)
	t.Run("beats-only", func(t *testing.T) {
		for name, b := range map[string]analyze.Backend{"go": analyze.Go, "rekordbox": analyze.Rekordbox} {
			t.Run(name, func(t *testing.T) {
				if b == analyze.Rekordbox {
					needRekordbox(t)
				}
				r, err := analyze.File(context.Background(), path, analyze.Options{Backend: b, NoCue: true, NoKey: true, NoLoudness: true,
					NoPhrase: true, NoWaveform: true})
				if err != nil {
					t.Fatal(err)
				}
				if r.BPM != g.BPM || !bytes.Equal(r.Tags.PQTZ, g.Tag("PQTZ")) {
					t.Errorf("BPM %d or the beat grid differs with the other analyses off", r.BPM)
				}
				if r.Key != nil || r.Phrase != nil || r.Cues != nil || r.Tags.PSSI != nil || r.Loudness != nil || r.Tags.PWV3 != nil {
					t.Errorf("key %v, phrase %v, cues %v, PSSI %d bytes, loudness %v, PWV3 %d bytes; want none", r.Key, r.Phrase, r.Cues,
						len(r.Tags.PSSI), r.Loudness, len(r.Tags.PWV3))
				}
			})
		}
	})
}

func TestStages(t *testing.T) {
	t.Run("unknown-backend", func(t *testing.T) {
		_, err := analyze.File(context.Background(), "track.mp3", analyze.Options{Stages: map[backend.Stage]analyze.Backend{backend.Key: "tensorflow"}})
		if !errors.Is(err, analyze.ErrBackend) {
			t.Errorf("error %v, want ErrBackend", err)
		}
	})
	t.Run("mixed", func(t *testing.T) {
		if testing.Short() {
			t.Skip("analyzes a whole track stage by stage")
		}
		needAssets(t)
		g, _ := golden.WiredTrack("230060979")
		r, err := analyze.File(context.Background(), fixture.WiredPath(t, g), analyze.Options{Stages: map[backend.Stage]analyze.Backend{
			backend.Key: "go", backend.Phrase: "go", backend.Waveform: "go"}})
		if err != nil {
			t.Fatal(err)
		}
		checkGolden(t, r, g)
	})
}

func TestCollection(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes whole collection tracks")
	}
	needAssets(t)
	t.Run("grid", func(t *testing.T) {
		for _, id := range []string{"43193276", "58790853", "70942706", "9215957", "92411257"} {
			t.Run(id, func(t *testing.T) {
				var g golden.CollectionTrack
				for _, c := range golden.Collection() {
					if c.ID == id {
						g = c
					}
				}
				r, err := analyze.File(context.Background(), fixture.CollectionPath(t, g), analyze.Options{BPMRange: g.Range, NoCue: true,
					NoKey: true, NoPhrase: true})
				if err != nil {
					t.Fatal(err)
				}
				if r.BPM != g.BPM || !bytes.Equal(r.Tags.PQTZ, g.PQTZ()) {
					t.Errorf("BPM %d (rekordbox %d) or the beat grid differs from rekordbox's PQTZ", r.BPM, g.BPM)
				}
			})
		}
	})
}
