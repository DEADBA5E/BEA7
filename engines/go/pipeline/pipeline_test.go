package pipeline

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/pcm"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

func engine(t testing.TB) *Engine {
	t.Helper()
	e, err := Default()
	if errors.Is(err, assets.ErrNoAssets) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func digest(v any) string {
	var b bytes.Buffer
	if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
		panic(err)
	}
	return golden.Digest(b.Bytes())
}

func stagesOf(id string, d *Decoded, r *Result) golden.Stages {
	s := r.Stages
	return golden.Stages{
		Acts:      digest(s.Acts),
		CueScores: digest(r.Cue.Scores),
		Focus:     digest(s.Focus),
		FocusBPM:  s.FocusBPM,
		ID:        id,
		LegacyBPM: s.LegacyBPM,
		MLBPM:     s.MLBPM,
		Offset:    s.Offset,
		PCM:       digest(pcm.Interleave(d.Legacy.L, d.Legacy.R)),
		Samples:   len(d.Legacy.L),
		Window:    s.Window,
	}
}

func checkDumps(t *testing.T, id string, d *Decoded, r *Result) {
	tr, ok, err := fixture.LookupStage("wired", id)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		return
	}
	s := r.Stages
	if !slices.Equal(pcm.Interleave(d.Legacy.L, d.Legacy.R), tr.I16(t, "pcm.s16")) {
		t.Error("decoded PCM differs from the app's (pcm.s16)")
	}
	if got, want := [7]int{int(s.LegacyBPM), int(s.Offset), s.Window[0], s.Window[1], int(s.MLBPM), int(s.FocusBPM), int(r.BPM)},
		[7]int{tr.Int("legacy_bpm_x100"), tr.Int("offset"), tr.Int("window_start"), tr.Int("window_count"), tr.Int("ml_bpm"),
			tr.Int("focus_bpm_x100"), tr.Int("final_bpm")}; got != want {
		t.Errorf("legacy BPM, offset, window, ML BPM, Focus BPM, BPM %v; app %v", got, want)
	}
	if !slices.EqualFunc(s.Acts, tr.F32(t, "acts.f32"), func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }) {
		t.Error("model activations differ from the app's (acts.f32)")
	}
	if c, ok, _ := fixture.LookupStage("cue/wired", id); ok && !slices.EqualFunc(r.Cue.Scores, c.F32(t, "scores.f32"),
		func(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }) {
		t.Error("cue scores differ from the app's (scores.f32)")
	}
}

func TestWired(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes the 16 Wired CD tracks")
	}
	e := engine(t)
	dir := fixture.Wired(t)
	t.Run("stages", func(t *testing.T) {
		for _, id := range []string{
			"110014017", "15495181", "17765000", "186220684", "209453219", "230060979", "241389004", "258455905",
			"2905472", "3151758", "64852368", "69443345", "72790926", "75837571", "76160460", "79570927",
		} {
			t.Run(id, func(t *testing.T) {
				t.Parallel()
				g, _ := golden.WiredTrack(id)
				path := filepath.Join(dir, g.File)
				d, err := Decode(path, m4a.DefaultBackend())
				if err != nil {
					t.Fatal(err)
				}
				r, err := e.Analyze(context.Background(), path, d, Options{NoKey: true})
				if err != nil {
					t.Fatal(err)
				}
				got := stagesOf(id, d, r)
				if want, _ := golden.WiredStages(id); got != want {
					b, _ := json.Marshal(got)
					t.Errorf("stages differ from internal/golden/stages.json:\n%s", b)
				}
				if !bytes.Equal(grid.PQTZTag(r.Beats), g.Tag("PQTZ")) {
					t.Error("beat grid differs from rekordbox's PQTZ")
				}
				checkDumps(t, id, d, r)
			})
		}
	})
}

func TestCollection(t *testing.T) {
	if testing.Short() {
		t.Skip("analyzes whole collection tracks")
	}
	e := engine(t)
	t.Run("stages", func(t *testing.T) {
		for _, id := range []string{"43193276", "58790853", "70942706", "9215957", "92411257"} {
			t.Run(id, func(t *testing.T) {
				var g golden.CollectionTrack
				for _, c := range golden.Collection() {
					if c.ID == id {
						g = c
					}
				}
				r, err := e.File(context.Background(), fixture.CollectionPath(t, g), Options{BPMRange: g.Range, NoCue: true, NoKey: true, NoPhrase: true})
				if err != nil {
					t.Fatal(err)
				}
				s := r.Stages
				if got, want := [4]int32{s.LegacyBPM, s.Offset, s.MLBPM, s.FocusBPM}, [4]int32{g.LegacyBPM, g.Offset, g.MLBPM, g.FocusBPM}; got != want {
					t.Errorf("legacy BPM, offset, ML BPM, Focus BPM %v; app %v", got, want)
				}
				focus := make([][3]int32, len(s.Focus))
				for i, b := range s.Focus {
					focus[i] = [3]int32{b.Pos, b.Num, b.BPM}
				}
				if !slices.Equal(focus, g.Focus) {
					t.Errorf("Focus beats differ from the app's (%d vs %d)", len(focus), len(g.Focus))
				}
				if r.BPM != g.BPM || !bytes.Equal(grid.PQTZTag(r.Beats), g.PQTZ()) {
					t.Errorf("BPM %d (app %d) or the beat grid differs from rekordbox's PQTZ", r.BPM, g.BPM)
				}
			})
		}
	})
}

func TestDecode(t *testing.T) {
	t.Run("format", func(t *testing.T) {
		for _, name := range []string{"track.wav", "track"} {
			t.Run(name, func(t *testing.T) {
				if _, err := Decode(name, nil); !errors.Is(err, ErrFormat) {
					t.Errorf("error %v, want ErrFormat", err)
				}
			})
		}
	})
}

func BenchmarkStages(b *testing.B) {
	e := engine(b)
	g, _ := golden.WiredTrack("15495181")
	path := fixture.WiredPath(b, g)
	ctx := context.Background()
	d, err := e.Decoder.Decode(ctx, path)
	if err != nil {
		b.Fatal(err)
	}
	r, err := e.Analyze(ctx, path, d, Options{})
	if err != nil {
		b.Fatal(err)
	}
	stages := []struct {
		name string
		run  func() error
	}{
		{"decode", func() error { _, err := e.Decoder.Decode(ctx, path); return err }},
		{"beats", func() error { _, err := e.Beat.Beats(ctx, d); return err }},
		{"key", func() error { _, err := e.Key.Key(ctx, d, r.Beats, r.BPM); return err }},
		{"phrase", func() error { _, err := e.Phrase.Phrase(ctx, d, r.Beats, r.BPM, 0); return err }},
		{"cue", func() error { _, err := e.Cue.Cues(ctx, path, d, r.Beats, r.Phrase); return err }},
		{"waveform", func() error { _, err := e.Waveform.Waveform(ctx, d); return err }},
		{"loudness", func() error { _, err := e.Loudness.Loudness(ctx, d); return err }},
		{"file", func() error { _, err := e.File(ctx, path, Options{}); return err }},
	}
	for _, s := range stages {
		b.Run(s.name, func(b *testing.B) {
			for b.Loop() {
				if err := s.run(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
