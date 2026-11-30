package pipeline

import (
	"context"
	"runtime/debug"

	"github.com/DEADBA5E/DEADBEA7/backend"
)

type engineBackend struct{ e *Engine }

func (e *Engine) Backend() backend.Backend { return engineBackend{e} }

func DefaultBackend() backend.Backend { return engineBackend{} }

func (b engineBackend) engine() (*Engine, error) {
	if b.e != nil {
		return b.e, nil
	}
	return Default()
}

func (engineBackend) Info(context.Context) (*backend.Info, error) {
	v := "(devel)"
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		v = bi.Main.Version
	}
	return &backend.Info{Name: "go", Stages: backend.AllStages, Version: v}, nil
}

func (b engineBackend) Analyze(ctx context.Context, r *backend.Request) (*backend.Result, error) {
	e, err := b.engine()
	if err != nil {
		return nil, err
	}
	pr, err := e.File(ctx, r.Path, Options{BPMRange: r.BPMRange, NoCue: !r.Wants(backend.Cues), NoKey: !r.Wants(backend.Key),
		NoLoudness: !r.Wants(backend.Loudness), NoPhrase: !r.Wants(backend.Phrase), NoWaveform: !r.Wants(backend.Waveform),
		PriorKey: r.PriorKey})
	if err != nil {
		return nil, err
	}
	out := &backend.Result{BPM: pr.BPM, Beats: pr.Beats, Loudness: pr.Loudness}
	if pr.Key != nil {
		out.Key = &pr.Key.Key
	}
	if pr.Phrase != nil {
		out.PSSI = pr.Phrase.PSSI()
	}
	if pr.Cue != nil {
		for _, c := range pr.Cue.Rows {
			out.Cues = append(out.Cues, backend.Cue{InFrame: c.InFrame, InMpegAbs: c.InMpegAbs, InMpegFrame: c.InMpegFrame, InMsec: c.InMsec,
				Kind: c.Kind})
		}
	}
	if pr.Waveform != nil {
		out.Waveform = pr.Waveform.Tags()
	}
	return out, nil
}

func (engineBackend) Close() error { return nil }
