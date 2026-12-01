package backendtest

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
	"github.com/DEADBA5E/DEADBEA7/internal/fixture"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
)

// ! Run checks that a backend implements the protocol and reproduces rekordbox's analysis of the
// ! Wired CD exactly (doc/spec/18-backends.md, conformance), whole-track and, when it has them,
// ! through its per-stage calls.
func Run(t *testing.T, b backend.Backend) {
	t.Run("info", func(t *testing.T) {
		i, err := b.Info(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if i.Name == "" || i.Version == "" {
			t.Errorf("name %q, version %q; want both", i.Name, i.Version)
		}
		if !slices.Contains(i.Stages, backend.Beats) {
			t.Errorf("stages %v lack the beat grid", i.Stages)
		}
		for _, s := range i.Stages {
			if !slices.Contains(backend.AllStages, s) {
				t.Errorf("unknown stage %d", s)
			}
		}
	})
	t.Run("missing-file", func(t *testing.T) {
		if _, err := b.Analyze(context.Background(), &backend.Request{BPMRange: 1, Path: filepath.Join(t.TempDir(), "absent.mp3"),
			Stages: backend.AllStages}); err == nil {
			t.Error("analyzed a file that does not exist")
		}
	})
	t.Run("wired", func(t *testing.T) { Wired(t, b) })
	t.Run("stages", func(t *testing.T) {
		i, err := b.Info(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range append([]backend.Stage{backend.Decode}, i.Stages...) {
			if !slices.Contains(i.Calls, s) {
				t.Skipf("no per-stage call for %s", s)
			}
		}
		Wired(t, backend.Compose(b, nil, nil))
	})
}

// ! Wired analyzes the 16 Wired CD tracks with every stage and checks them against the goldens; it
// ! skips without the audio and in -short runs.
func Wired(t *testing.T, b backend.Backend) {
	if testing.Short() {
		t.Skip("analyzes the 16 Wired CD tracks")
	}
	dir := fixture.Wired(t)
	for _, g := range golden.Wired() {
		t.Run(g.ID, func(t *testing.T) {
			t.Parallel()
			r, err := b.Analyze(context.Background(), &backend.Request{BPMRange: 1, Path: filepath.Join(dir, g.File), Stages: backend.AllStages})
			if err != nil {
				t.Fatal(err)
			}
			Check(t, r, g)
		})
	}
}

func Check(t *testing.T, r *backend.Result, g golden.Track) {
	t.Helper()
	if r.BPM != g.BPM {
		t.Errorf("BPM*100 %d, rekordbox %d", r.BPM, g.BPM)
	}
	if !bytes.Equal(grid.PQTZTag(r.Beats), g.Tag("PQTZ")) {
		t.Errorf("beat grid (%d beats) differs from rekordbox's PQTZ", len(r.Beats))
	}
	if !bytes.Equal(grid.PQT2Tag(r.Beats, 1, 0, 0), g.Tag("PQT2")) {
		t.Error("PQT2 differs from rekordbox's")
	}
	if r.Key == nil || key.Name(*r.Key) != g.Key {
		t.Errorf("key %v, rekordbox %s", r.Key, g.Key)
	}
	if !bytes.Equal(golden.MaskPSSI(r.PSSI), golden.MaskPSSI(g.Tag("PSSI"))) {
		t.Errorf("PSSI (%d bytes) differs from rekordbox's (%d)", len(r.PSSI), len(g.Tag("PSSI")))
	}
	want := make([]backend.Cue, len(g.Cues))
	for i, c := range g.Cues {
		want[i] = backend.Cue(c)
	}
	if !slices.Equal(r.Cues, want) {
		t.Errorf("cues %v, rekordbox %v", r.Cues, want)
	}
	w, _ := golden.WiredWave(g.ID)
	for name, digest := range w.Tags {
		if golden.Digest(r.Waveform[name]) != digest {
			t.Errorf("%s (%d bytes) differs from rekordbox's", name, len(r.Waveform[name]))
		}
	}
	l, wl := r.Loudness, w.Loudness
	if l == nil || l.LUFS != wl.LUFS || l.SamplePeak != wl.SamplePeak || l.AutoGainDB != wl.AutoGainDB || float64(l.Gain) != wl.Gain ||
		float64(l.Peak) != wl.Peak {
		t.Errorf("loudness %+v, rekordbox %+v", l, wl)
	}
}
