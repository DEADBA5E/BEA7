package pipeline

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/DEADBA5E/DEADBEA7/backend"
)

func TestVersion(t *testing.T) {
	t.Run("module", func(t *testing.T) {
		for _, tc := range []struct {
			bi   debug.BuildInfo
			name string
			want string
		}{
			{debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "v1.2.0"}}, "command", "v1.2.0"},
			{debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "(devel)"}}, "devel", "(devel)"},
			{debug.BuildInfo{Deps: []*debug.Module{{Path: "example.com/x", Version: "v9"}, {Path: modulePath, Version: "v1.3.0"}},
				Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "library", "v1.3.0"},
			{debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Replace: &debug.Module{Path: "../DEADBEA7"}, Version: "v1.3.0"}},
				Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "replaced-local", "(devel)"},
			{debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Replace: &debug.Module{Path: "example.com/fork", Version: "v1.3.1"},
				Version: "v1.3.0"}}, Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "replaced-fork", "example.com/fork@v1.3.1"},
			{debug.BuildInfo{Main: debug.Module{Path: "example.com/app", Version: "v5.0.0"}}, "absent", "(devel)"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := versionIn(&tc.bi); got != tc.want {
					t.Errorf("version %q, want %q", got, tc.want)
				}
			})
		}
	})
}

func TestStageCalls(t *testing.T) {
	t.Run("bpm-range", func(t *testing.T) {
		for _, tc := range []struct {
			index int
			name  string
		}{{0, "default"}, {11, "above"}, {-1, "negative"}} {
			t.Run(tc.name, func(t *testing.T) {
				b := DefaultBackend().(backend.Stager)
				if _, err := b.Beats(context.Background(), &backend.Audio{PCM: filepath.Join(t.TempDir(), "absent.pcm")}, tc.index); err == nil ||
					!strings.Contains(err.Error(), "BPM range") {
					t.Errorf("error %v, want the BPM range rejected", err)
				}
			})
		}
	})
	t.Run("released-bound", func(t *testing.T) {
		b := DefaultBackend().(engineBackend)
		for i := range 3 * recentReleases {
			b.Release(context.Background(), &backend.Audio{PCM: fmt.Sprintf("/t/%d.pcm", i)})
		}
		if len(b.audio.gone) != recentReleases || len(b.audio.order) != recentReleases || !b.audio.gone[fmt.Sprintf("/t/%d.pcm", 3*recentReleases-1)] {
			t.Errorf("%d released paths remembered (%d in order), want the last %d", len(b.audio.gone), len(b.audio.order), recentReleases)
		}
	})
	t.Run("release", func(t *testing.T) {
		for _, tc := range []struct {
			cancelled bool
			name      string
			released  bool
		}{
			{false, "kept", false},
			{true, "cancelled", false},
			{false, "released", true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "a.pcm")
				pcm := PCM{Channels: 1, L: []float32{1, 2}, SR: 44100}
				if err := WritePCM(path, &Decoded{Legacy: pcm, ML: pcm, ReaderSR: 44100}); err != nil {
					t.Fatal(err)
				}
				b := DefaultBackend().(engineBackend)
				a := &backend.Audio{PCM: path}
				if tc.released {
					b.Release(context.Background(), a)
				}
				ctx, cancel := context.WithCancel(context.Background())
				if tc.cancelled {
					cancel()
				}
				defer cancel()
				if _, err := b.decoded(ctx, a); err != nil {
					t.Fatal(err)
				}
				if kept := b.audio.m[path] != nil; kept != (!tc.cancelled && !tc.released) {
					t.Errorf("kept %v after a cancelled (%v) or released (%v) call", kept, tc.cancelled, tc.released)
				}
			})
		}
	})
}
