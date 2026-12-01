package plugin_test

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
)

const envServe = "DEADBEA7_TEST_SERVE_FAKE"

func TestMain(m *testing.M) {
	if os.Getenv(envServe) == "1" {
		plugin.Serve(fake{})
		return
	}
	os.Exit(m.Run())
}

type fake struct{}

func (fake) Info(context.Context) (*backend.Info, error) {
	return &backend.Info{Calls: []backend.Stage{backend.Decode, backend.Beats}, Name: "fake", Stages: []backend.Stage{backend.Beats, backend.Loudness},
		Version: "1.2.3"}, nil
}

func (fake) Decode(_ context.Context, path, dir string) (*backend.Audio, error) {
	return &backend.Audio{PCM: dir + "/x.pcm", Source: path}, nil
}

func (fake) Beats(_ context.Context, a *backend.Audio, bpmRange int) (*backend.Grid, error) {
	return &backend.Grid{BPM: int32(bpmRange), Beats: sample().Beats}, nil
}

func (fake) Key(_ context.Context, a *backend.Audio, g *backend.Grid) (*int, error) {
	if a.PCM == "/nokey" {
		return nil, nil
	}
	k := len(g.Beats)
	return &k, nil
}

func (fake) Phrase(_ context.Context, a *backend.Audio, g *backend.Grid, priorKey int) ([]byte, error) {
	return []byte(a.Source + string(rune('0'+priorKey))), nil
}

func (fake) Cues(_ context.Context, _ *backend.Audio, g *backend.Grid, pssi []byte) ([]backend.Cue, error) {
	return []backend.Cue{{InMsec: int(g.BPM), Kind: len(pssi)}}, nil
}

func (fake) Waveform(context.Context, *backend.Audio) (map[string][]byte, error) {
	return nil, errors.Wrap(backend.ErrUnimplemented, "no waveforms")
}

func (fake) Loudness(context.Context, *backend.Audio) (*loudness.Result, error) {
	return sample().Loudness, nil
}

func (fake) Release(_ context.Context, a *backend.Audio) error {
	if a.PCM != "/a.pcm" {
		return errors.New("unknown audio")
	}
	return nil
}

func (fake) Analyze(ctx context.Context, r *backend.Request) (*backend.Result, error) {
	switch r.Path {
	case "/block":
		<-ctx.Done()
		return nil, ctx.Err()
	case "/error":
		return nil, errors.New("no audio stream")
	case "/large":
		return &backend.Result{Waveform: map[string][]byte{"PWV5": make([]byte, 8<<20)}}, nil
	}
	res := sample()
	res.BPM = int32(r.BPMRange*100 + r.PriorKey)
	for _, s := range r.Stages {
		res.PSSI = append(res.PSSI, byte(s))
	}
	return res, nil
}

func (fake) Close() error { return nil }

func sample() *backend.Result {
	k := 19
	return &backend.Result{
		Beats:    []grid.DetailedBeatInfo{{BPM: 12584, Frac: 748, Ms: 470, Num: 2}, {BPM: 65535, Frac: 999, Ms: math.MaxUint32, Num: 4}},
		Cues:     []backend.Cue{{InFrame: 285, InMpegAbs: 18491, InMpegFrame: 142, InMsec: 1901, Kind: 1}},
		Key:      &k,
		Loudness: &loudness.Result{AutoGainDB: math.Inf(1), Gain: float32(math.Inf(1)), LUFS: math.Inf(-1), Peak: 0x1p-149, SamplePeak: 0},
		Waveform: map[string][]byte{"PWAV": {1, 2, 3}, "PWVC": {}},
	}
}

func start(t *testing.T) backend.Backend {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), envServe+"=1")
	b, err := plugin.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b
}

func TestPlugin(t *testing.T) {
	b := start(t)
	ctx := context.Background()
	t.Run("info", func(t *testing.T) {
		i, err := b.Info(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if want := (&backend.Info{Calls: []backend.Stage{backend.Decode, backend.Beats}, Name: "fake",
			Stages: []backend.Stage{backend.Beats, backend.Loudness}, Version: "1.2.3"}); !reflect.DeepEqual(i, want) {
			t.Errorf("info %+v, want %+v", i, want)
		}
	})
	t.Run("analyze", func(t *testing.T) {
		for name, check := range map[string]func(t *testing.T){
			"cancel": func(t *testing.T) {
				ctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
				defer cancel()
				if _, err := b.Analyze(ctx, &backend.Request{Path: "/block"}); !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("error %v, want the deadline", err)
				}
			},
			"concurrent": func(t *testing.T) {
				ctx, cancel := context.WithCancel(ctx)
				defer cancel()
				blocked := make(chan error, 1)
				go func() {
					_, err := b.Analyze(ctx, &backend.Request{Path: "/block"})
					blocked <- err
				}()
				var wg sync.WaitGroup
				for i := range 8 {
					wg.Go(func() {
						if r, err := b.Analyze(ctx, &backend.Request{BPMRange: i, Path: "/a.mp3"}); err != nil || r.BPM != int32(100*i) {
							t.Errorf("call %d: BPM %v, error %v", i, r, err)
						}
					})
				}
				wg.Wait()
				cancel()
				if err := <-blocked; !errors.Is(err, context.Canceled) {
					t.Errorf("blocked call error %v, want cancelled", err)
				}
			},
			"empty": func(t *testing.T) {
				got, err := b.Analyze(ctx, &backend.Request{Path: "/large"})
				if err != nil {
					t.Fatal(err)
				}
				if got.Key != nil || got.PSSI != nil || got.Cues != nil || got.Loudness != nil || len(got.Waveform["PWV5"]) != 8<<20 {
					t.Errorf("key %v, PSSI %v, cues %v, loudness %v, %d-byte PWV5; want only the 8 MiB PWV5", got.Key, got.PSSI, got.Cues,
						got.Loudness, len(got.Waveform["PWV5"]))
				}
			},
			"error": func(t *testing.T) {
				if _, err := b.Analyze(ctx, &backend.Request{Path: "/error"}); err == nil || !strings.Contains(err.Error(), "no audio stream") {
					t.Errorf("error %v, want the backend's", err)
				}
			},
			"request": func(t *testing.T) {
				got, err := b.Analyze(ctx, &backend.Request{BPMRange: 3, Path: "/a.mp3", PriorKey: 7, Stages: []backend.Stage{backend.Key, backend.Cues}})
				if err != nil {
					t.Fatal(err)
				}
				if got.BPM != 307 || !reflect.DeepEqual(got.PSSI, []byte{byte(backend.Key), byte(backend.Cues)}) {
					t.Errorf("the backend saw BPM range*100+prior key %d and stages %v, want 307 and [2 4]", got.BPM, got.PSSI)
				}
			},
			"result": func(t *testing.T) {
				got, err := b.Analyze(ctx, &backend.Request{Path: "/a.mp3"})
				if err != nil {
					t.Fatal(err)
				}
				if want := sample(); !reflect.DeepEqual(got, want) {
					t.Errorf("result %+v\nwant   %+v", got, want)
				}
			},
		} {
			t.Run(name, func(t *testing.T) { check(t) })
		}
	})
	t.Run("stages", func(t *testing.T) {
		st := b.(backend.Stager)
		a := &backend.Audio{PCM: "/a.pcm", Source: "/a.mp3"}
		g := &backend.Grid{BPM: 12584, Beats: sample().Beats}
		for name, check := range map[string]func(t *testing.T){
			"beats": func(t *testing.T) {
				got, err := st.Beats(ctx, a, 3)
				if err != nil || got.BPM != 3 || !reflect.DeepEqual(got.Beats, sample().Beats) {
					t.Errorf("grid %+v, error %v", got, err)
				}
			},
			"cues": func(t *testing.T) {
				got, err := st.Cues(ctx, a, g, []byte("PSSI"))
				if err != nil || !reflect.DeepEqual(got, []backend.Cue{{InMsec: 12584, Kind: 4}}) {
					t.Errorf("cues %+v, error %v", got, err)
				}
			},
			"decode": func(t *testing.T) {
				got, err := st.Decode(ctx, "/a.mp3", "/tmp")
				if err != nil || *got != (backend.Audio{PCM: "/tmp/x.pcm", Source: "/a.mp3"}) {
					t.Errorf("audio %+v, error %v", got, err)
				}
			},
			"key": func(t *testing.T) {
				got, err := st.Key(ctx, a, g)
				if err != nil || got == nil || *got != 2 {
					t.Errorf("key %v, error %v", got, err)
				}
				if got, err := st.Key(ctx, &backend.Audio{PCM: "/nokey"}, g); err != nil || got != nil {
					t.Errorf("key %v, error %v; want none", got, err)
				}
			},
			"loudness": func(t *testing.T) {
				if got, err := st.Loudness(ctx, a); err != nil || !reflect.DeepEqual(got, sample().Loudness) {
					t.Errorf("loudness %+v, error %v", got, err)
				}
			},
			"phrase": func(t *testing.T) {
				if got, err := st.Phrase(ctx, a, g, 7); err != nil || string(got) != "/a.mp37" {
					t.Errorf("PSSI %q, error %v", got, err)
				}
			},
			"release": func(t *testing.T) {
				if err := st.Release(ctx, a); err != nil {
					t.Error(err)
				}
				if err := st.Release(ctx, &backend.Audio{PCM: "/b.pcm"}); err == nil || !strings.Contains(err.Error(), "unknown audio") {
					t.Errorf("error %v, want the backend's", err)
				}
			},
			"unimplemented": func(t *testing.T) {
				if _, err := st.Waveform(ctx, a); !errors.Is(err, backend.ErrUnimplemented) {
					t.Errorf("error %v, want ErrUnimplemented", err)
				}
			},
		} {
			t.Run(name, func(t *testing.T) { check(t) })
		}
	})
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, plugin.Prefix+"fake")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, plugin.Prefix+"noexec"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(plugin.EnvPath, dir)
	t.Run("find", func(t *testing.T) {
		for _, tc := range []struct{ backend, name, want string }{
			{"fake", "found", exe}, {"noexec", "not-executable", ""}, {"../fake", "path", ""}, {"", "empty", ""}, {"absent", "absent", ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := plugin.Find(tc.backend)
				if tc.want == "" {
					if !errors.Is(err, plugin.ErrNotFound) {
						t.Errorf("path %q, error %v; want ErrNotFound", got, err)
					}
					return
				}
				if err != nil || got != tc.want {
					t.Errorf("path %q, error %v; want %s", got, err, tc.want)
				}
			})
		}
	})
	t.Run("list", func(t *testing.T) {
		if got := plugin.List()["fake"]; got != exe {
			t.Errorf("fake at %q, want %s", got, exe)
		}
		if _, ok := plugin.List()["noexec"]; ok {
			t.Error("listed a file that is not executable")
		}
	})
}
