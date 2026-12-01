package backend_test

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
)

type fake struct {
	block   bool
	calls   []backend.Stage
	failing backend.Stage
	id      int
	log     []string
	mu      sync.Mutex
	version string
}

func newFake(id int, version string, calls ...backend.Stage) *fake {
	if calls == nil {
		calls = append([]backend.Stage{backend.Decode}, backend.AllStages...)
	}
	return &fake{calls: calls, id: id, version: version}
}

func (f *fake) record(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, s)
}

func (f *fake) called(s string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.log {
		if c == s {
			n++
		}
	}
	return n
}

func (f *fake) check(s backend.Stage, a *backend.Audio) error {
	f.record(s.String())
	if a != nil {
		if _, err := os.Stat(a.PCM); err != nil {
			return err
		}
	}
	if s == f.failing {
		return errors.New("stage failed")
	}
	return nil
}

func (f *fake) Info(context.Context) (*backend.Info, error) {
	return &backend.Info{Calls: f.calls, Name: "fake", Stages: backend.AllStages, Version: f.version}, nil
}

func (f *fake) Analyze(context.Context, *backend.Request) (*backend.Result, error) {
	return nil, errors.New("whole-track call")
}

func (*fake) Close() error { return nil }

func (f *fake) Decode(_ context.Context, path, dir string) (*backend.Audio, error) {
	if err := f.check(backend.Decode, nil); err != nil {
		return nil, err
	}
	pcm := filepath.Join(dir, "a.pcm")
	if err := os.WriteFile(pcm, []byte(path), 0o644); err != nil {
		return nil, err
	}
	return &backend.Audio{PCM: pcm, Source: path}, nil
}

func (f *fake) Beats(_ context.Context, a *backend.Audio, bpmRange int) (*backend.Grid, error) {
	if err := f.check(backend.Beats, a); err != nil {
		return nil, err
	}
	return &backend.Grid{BPM: int32(12000 + bpmRange), Beats: []grid.DetailedBeatInfo{{BPM: 12000, Ms: uint32(f.id), Num: 1}}}, nil
}

func (f *fake) Key(_ context.Context, a *backend.Audio, g *backend.Grid) (*int, error) {
	if err := f.check(backend.Key, a); err != nil {
		return nil, err
	}
	k := f.id*100 + int(g.Beats[0].Ms)
	return &k, nil
}

func (f *fake) Phrase(_ context.Context, a *backend.Audio, g *backend.Grid, priorKey int) ([]byte, error) {
	if err := f.check(backend.Phrase, a); err != nil {
		return nil, err
	}
	return []byte{byte(f.id), byte(g.Beats[0].Ms), byte(priorKey)}, nil
}

func (f *fake) Cues(_ context.Context, a *backend.Audio, g *backend.Grid, pssi []byte) ([]backend.Cue, error) {
	if err := f.check(backend.Cues, a); err != nil {
		return nil, err
	}
	return []backend.Cue{{InMsec: f.id, Kind: int(pssi[0])}}, nil
}

func (f *fake) Waveform(ctx context.Context, a *backend.Audio) (map[string][]byte, error) {
	if err := f.check(backend.Waveform, a); err != nil {
		return nil, err
	}
	if f.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return map[string][]byte{"PWAV": {byte(f.id)}}, nil
}

func (f *fake) Loudness(_ context.Context, a *backend.Audio) (*loudness.Result, error) {
	if err := f.check(backend.Loudness, a); err != nil {
		return nil, err
	}
	return &loudness.Result{LUFS: float64(-f.id)}, nil
}

func (f *fake) Release(_ context.Context, a *backend.Audio) error {
	f.record("release")
	return nil
}

func track(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "track.mp3")
	if err := os.WriteFile(path, []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func all(path string) *backend.Request {
	return &backend.Request{BPMRange: 2, Path: path, PriorKey: 5, Stages: backend.AllStages}
}

func TestCompose(t *testing.T) {
	ctx := context.Background()
	t.Run("mixed", func(t *testing.T) {
		a, b := newFake(1, "1"), newFake(2, "1")
		r, err := backend.Compose(a, map[backend.Stage]backend.Backend{backend.Beats: b, backend.Cues: b, backend.Loudness: b}, nil).
			Analyze(ctx, all(track(t)))
		if err != nil {
			t.Fatal(err)
		}
		if r.BPM != 12002 || r.Beats[0].Ms != 2 || *r.Key != 102 || string(r.PSSI) != "\x01\x02\x05" || r.Cues[0] != (backend.Cue{InMsec: 2, Kind: 1}) ||
			r.Waveform["PWAV"][0] != 1 || r.Loudness.LUFS != -2 {
			t.Errorf("result %+v: want b's grid, cues and loudness on a's decode, a's key, phrase and waveform", r)
		}
		for _, f := range []*fake{a, b} {
			if f.called("release") != 1 {
				t.Errorf("fake %d released %d times, want 1", f.id, f.called("release"))
			}
		}
		if a.called("decode") != 1 || b.called("decode") != 0 {
			t.Errorf("decoded %d times by the default, %d by the other; want once by the default", a.called("decode"), b.called("decode"))
		}
	})
	t.Run("decoder", func(t *testing.T) {
		a, b := newFake(1, "1"), newFake(2, "1")
		if _, err := backend.Compose(a, map[backend.Stage]backend.Backend{backend.Decode: b}, nil).Analyze(ctx, all(track(t))); err != nil {
			t.Fatal(err)
		}
		if a.called("decode") != 0 || b.called("decode") != 1 || a.called("release") != 1 || b.called("release") != 1 {
			t.Errorf("decodes %d/%d, releases %d/%d; want the chosen decoder only, both released", a.called("decode"), b.called("decode"),
				a.called("release"), b.called("release"))
		}
	})
	t.Run("stages", func(t *testing.T) {
		a := newFake(1, "1")
		r, err := backend.Compose(a, nil, nil).Analyze(ctx, &backend.Request{Path: track(t), Stages: []backend.Stage{backend.Cues}})
		if err != nil {
			t.Fatal(err)
		}
		if r.PSSI != nil || r.Key != nil || r.Waveform != nil || r.Loudness != nil || len(r.Cues) != 1 || a.called("phrase") != 1 {
			t.Errorf("result %+v, %d phrase calls; want only cues, placed on phrases that are not returned", r, a.called("phrase"))
		}
	})
	t.Run("bpm-range", func(t *testing.T) {
		a := newFake(1, "1")
		if _, err := backend.Compose(a, nil, nil).Analyze(ctx, &backend.Request{BPMRange: 11, Path: track(t)}); err == nil || a.called("decode") != 0 {
			t.Errorf("error %v after %d decodes; want the range rejected before decoding", err, a.called("decode"))
		}
	})
	t.Run("unimplemented", func(t *testing.T) {
		a, b := newFake(1, "1"), newFake(2, "1", backend.Beats)
		_, err := backend.Compose(a, map[backend.Stage]backend.Backend{backend.Key: b}, nil).Analyze(ctx, all(track(t)))
		if !errors.Is(err, backend.ErrUnimplemented) || a.called("decode") != 0 {
			t.Errorf("error %v after %d decodes; want ErrUnimplemented before decoding", err, a.called("decode"))
		}
	})
	t.Run("error", func(t *testing.T) {
		a := newFake(1, "1")
		a.failing = backend.Key
		_, err := backend.Compose(a, nil, nil).Analyze(ctx, all(track(t)))
		if err == nil || !strings.Contains(err.Error(), "key: stage failed") || a.called("release") != 1 {
			t.Errorf("error %v, %d releases; want the key stage's error and the audio released", err, a.called("release"))
		}
	})
	t.Run("cancel", func(t *testing.T) {
		for _, tc := range []struct {
			failing backend.Stage
			name    string
		}{
			{backend.Beats, "beats"},
			{backend.Decode, "decode"},
			{backend.Key, "key"},
			{backend.Loudness, "loudness"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				a := newFake(1, "1")
				a.block, a.failing = true, tc.failing
				done := make(chan error, 1)
				go func() {
					_, err := backend.Compose(a, nil, nil).Analyze(ctx, all(track(t)))
					done <- err
				}()
				select {
				case err := <-done:
					if want := tc.name + ": stage failed"; err == nil || err.Error() != want {
						t.Errorf("error %v, want only %q", err, want)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("a failed stage left the waveform running")
				}
			})
		}
	})
	t.Run("unwritable-cache", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(dir, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := backend.Compose(newFake(1, "1"), nil, &backend.Cache{Dir: dir}).Analyze(ctx, all(track(t))); err != nil {
			t.Errorf("error %v; a cache that can't be written must not fail the analysis", err)
		}
	})
	t.Run("keys", func(t *testing.T) {
		c := &backend.Cache{Dir: t.TempDir()}
		if _, err := backend.Compose(newFake(0, "1"), nil, c).Analyze(ctx, all(track(t))); err != nil {
			t.Fatal(err)
		}
		var got []string
		filepath.WalkDir(c.Dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				got = append(got, d.Name()[:16])
			}
			return err
		})
		slices.Sort(got)
		if want := []string{"128bc2eeb5b0c6fe", "2b24b03db8afc43f", "615d5a04c476dd00", "d10090c1d6b2415c", "eead909e1e114b91", "fcc68b7df6601176"}; !slices.Equal(got, want) {
			t.Errorf("cache files %q, want %q: the keys must not depend on the process", got, want)
		}
	})
	t.Run("cache", func(t *testing.T) {
		c := &backend.Cache{Dir: t.TempDir()}
		first, err := backend.Compose(newFake(0, "1"), nil, c).Analyze(ctx, all(track(t)))
		if err != nil {
			t.Fatal(err)
		}
		if first.Key == nil || *first.Key != 0 || first.Loudness == nil {
			t.Fatalf("key %v, loudness %v; want key 0 and a zero loudness", first.Key, first.Loudness)
		}
		for _, tc := range []struct {
			audio   string
			decoder string
			decodes int
			name    string
			version string
		}{
			{"audio", "", 0, "hit", "1"},
			{"audio", "", 1, "version", "2"},
			{"audio", "", 1, "dirty", "1.0.0+dirty assets 1a2b3c"},
			{"audio", "", 1, "devel", "(devel) assets 1a2b3c"},
			{"audio", "", 1, "unidentified-assets", "v1.0.0 assets (devel) unidentified"},
			{"audio", "2", 1, "decoder", "1"},
			{"other audio", "", 1, "audio", "1"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "copy.mp3")
				if err := os.WriteFile(path, []byte(tc.audio), 0o644); err != nil {
					t.Fatal(err)
				}
				f := newFake(0, tc.version)
				var use map[backend.Stage]backend.Backend
				dec := f
				if tc.decoder != "" {
					dec = newFake(0, tc.decoder)
					use = map[backend.Stage]backend.Backend{backend.Decode: dec}
				}
				r, err := backend.Compose(f, use, c).Analyze(ctx, all(path))
				if err != nil {
					t.Fatal(err)
				}
				if dec.called("decode") != tc.decodes {
					t.Errorf("%d decodes, want %d", dec.called("decode"), tc.decodes)
				}
				if r.BPM != first.BPM || r.Key == nil || *r.Key != *first.Key || !slices.Equal(r.PSSI, first.PSSI) || r.Loudness == nil ||
					*r.Loudness != *first.Loudness {
					t.Errorf("result %+v, first %+v", r, first)
				}
			})
		}
	})
}
