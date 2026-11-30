package rekordbox

import (
	"context"

	"github.com/DEADBA5E/DEADBEA7/backend"
)

type analyzer struct{}

func Backend() backend.Backend { return analyzer{} }

func (analyzer) Info(ctx context.Context) (*backend.Info, error) {
	rt, err := Default(ctx)
	if err != nil {
		return nil, err
	}
	return &backend.Info{Name: "rekordbox", Stages: backend.AllStages, Version: rt.Version}, nil
}

func (analyzer) Analyze(ctx context.Context, r *backend.Request) (*backend.Result, error) {
	rr, err := Analyze(ctx, r.Path, Options{BPMRange: r.BPMRange, NoCue: !r.Wants(backend.Cues), NoKey: !r.Wants(backend.Key),
		NoPhrase: !r.Wants(backend.Phrase), NoWave: !r.Wants(backend.Waveform) && !r.Wants(backend.Loudness), PriorKey: r.PriorKey})
	if err != nil {
		return nil, err
	}
	out := &backend.Result{BPM: rr.BPM, Beats: rr.Beats, Loudness: rr.Loudness, PSSI: rr.PSSI, Waveform: rr.Waveform}
	if rr.Key >= 0 {
		out.Key = &rr.Key
	}
	for _, c := range rr.Cues {
		out.Cues = append(out.Cues, backend.Cue(c))
	}
	return out, nil
}

func (analyzer) Close() error { return nil }
