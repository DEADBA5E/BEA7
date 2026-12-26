package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

type crashing struct{ stage string }

func (c crashing) crash(stage string) {
	if c.stage == stage {
		var s []int
		_ = s[len(stage)]
	}
}

func (c crashing) Waveform(context.Context, *Decoded) (*waveform.Result, error) {
	c.crash("waveform")
	return &waveform.Result{}, nil
}

func (c crashing) Loudness(context.Context, *Decoded) (*loudness.Result, error) {
	c.crash("loudness")
	return &loudness.Result{}, nil
}

func (c crashing) Beats(context.Context, *Decoded) (*Stages, error) {
	return &Stages{SR: 44100}, nil
}

func (c crashing) Key(context.Context, *Decoded, []grid.DetailedBeatInfo, int32) (*key.Result, error) {
	c.crash("key")
	return &key.Result{}, nil
}

func TestStageCrash(t *testing.T) {
	t.Run("stages", func(t *testing.T) {
		for _, tc := range []struct {
			o     Options
			stage string
		}{
			{Options{NoBeats: true}, "waveform"},
			{Options{NoBeats: true}, "loudness"},
			{Options{NoCue: true, NoPhrase: true}, "waveform"},
			{Options{NoCue: true, NoPhrase: true}, "key"},
		} {
			c := crashing{tc.stage}
			e := &Engine{Beat: c, Key: c, Loudness: c, Waveform: c}
			_, err := e.Analyze(t.Context(), "a.flac", &Decoded{}, tc.o)
			if !errors.Is(err, ErrCrash) || !strings.HasPrefix(err.Error(), tc.stage+": panic: ") || !strings.Contains(err.Error(), "index out of range") {
				t.Errorf("%s crash, beats %v: %v, want the stage's panic as its error", tc.stage, !tc.o.NoBeats, err)
			}
		}
	})
}
