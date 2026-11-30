package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/cue"
	"github.com/DEADBA5E/DEADBEA7/loudness"
	"github.com/DEADBA5E/DEADBEA7/phrase"
)

type engineBackend struct {
	audio *audioCache
	e     *Engine
}

func (e *Engine) Backend() backend.Backend {
	return engineBackend{audio: &audioCache{m: map[string]*Decoded{}}, e: e}
}

func DefaultBackend() backend.Backend {
	return engineBackend{audio: &audioCache{m: map[string]*Decoded{}}}
}

func (b engineBackend) engine() (*Engine, error) {
	if b.e != nil {
		return b.e, nil
	}
	return Default()
}

// ! A backend over a caller's own Engine (its own pack or stage analyzers) reports a development
// ! version, so its results never share cache entries with the default engine's.
func (b engineBackend) Info(context.Context) (*backend.Info, error) {
	v := "(devel) custom engine"
	if b.e == nil {
		v = moduleVersion() + " assets " + assetID()
	}
	return &backend.Info{Calls: append([]backend.Stage{backend.Decode}, backend.AllStages...), Name: "go", Stages: backend.AllStages,
		Version: v}, nil
}

// ! assetID names the rekordbox assets in the version; assets that can't be identified make the
// ! version a development one, so results computed from them are never cached.
func assetID() string {
	p, err := assets.Open()
	if err != nil {
		return "(devel) unidentified"
	}
	id, err := p.ID()
	if err != nil {
		return "(devel) unidentified"
	}
	return id
}

const modulePath = "github.com/DEADBA5E/DEADBEA7"

// ! moduleVersion is the version of this module in the running program, which is the main module
// ! only for DEADBEA7's own commands; anything else (a replace by a local path, no build info)
// ! counts as a development build.
func moduleVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "(devel)"
	}
	return versionIn(bi)
}

func versionIn(bi *debug.BuildInfo) string {
	m := &bi.Main
	if m.Path != modulePath {
		i := slices.IndexFunc(bi.Deps, func(d *debug.Module) bool { return d.Path == modulePath })
		if i < 0 {
			return "(devel)"
		}
		m = bi.Deps[i]
	}
	if m.Replace != nil {
		if m.Replace.Version == "" {
			return "(devel)"
		}
		return m.Replace.Path + "@" + m.Replace.Version
	}
	if m.Version == "" {
		return "(devel)"
	}
	return m.Version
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
		out.Cues = cueRows(pr.Cue.Rows)
	}
	if pr.Waveform != nil {
		out.Waveform = pr.Waveform.Tags()
	}
	return out, nil
}

func (engineBackend) Close() error { return nil }

// ! audioCache keeps the tracks this backend decoded or read, by PCM path, until Release, so the
// ! stage calls of one analysis decode and read once.
type audioCache struct {
	m  map[string]*Decoded
	mu sync.Mutex
}

func (b engineBackend) decoded(a *backend.Audio) (*Decoded, error) {
	b.audio.mu.Lock()
	d := b.audio.m[a.PCM]
	b.audio.mu.Unlock()
	if d != nil {
		return d, nil
	}
	d, err := ReadPCM(a.PCM)
	if err != nil {
		return nil, err
	}
	b.audio.mu.Lock()
	defer b.audio.mu.Unlock()
	if prev := b.audio.m[a.PCM]; prev != nil {
		return prev, nil
	}
	b.audio.m[a.PCM] = d
	return d, nil
}

func (b engineBackend) Decode(ctx context.Context, path, dir string) (*backend.Audio, error) {
	e, err := b.engine()
	if err != nil {
		return nil, err
	}
	d, err := e.Decoder.Decode(ctx, path)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.pcm")
	if err != nil {
		return nil, errors.Wrap(err, "pipeline: decode")
	}
	f.Close()
	if err := WritePCM(f.Name(), d); err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	b.audio.mu.Lock()
	b.audio.m[f.Name()] = d
	b.audio.mu.Unlock()
	return &backend.Audio{PCM: f.Name(), Source: path}, nil
}

func (b engineBackend) Release(_ context.Context, a *backend.Audio) error {
	b.audio.mu.Lock()
	defer b.audio.mu.Unlock()
	delete(b.audio.m, a.PCM)
	return nil
}

func (b engineBackend) Beats(ctx context.Context, a *backend.Audio, bpmRange int) (*backend.Grid, error) {
	e, d, err := b.prepare(a)
	if err != nil {
		return nil, err
	}
	s, err := e.Beat.Beats(ctx, d)
	if err != nil {
		return nil, err
	}
	beats, bpm := s.Grid(bpmRange)
	return &backend.Grid{BPM: bpm, Beats: beats}, nil
}

func (b engineBackend) Key(ctx context.Context, a *backend.Audio, g *backend.Grid) (*int, error) {
	e, d, err := b.prepare(a)
	if err != nil {
		return nil, err
	}
	r, err := e.Key.Key(ctx, d, g.Beats, g.BPM)
	if err != nil || r == nil {
		return nil, err
	}
	return &r.Key, nil
}

func (b engineBackend) Phrase(ctx context.Context, a *backend.Audio, g *backend.Grid, priorKey int) ([]byte, error) {
	e, d, err := b.prepare(a)
	if err != nil {
		return nil, err
	}
	p, err := e.Phrase.Phrase(ctx, d, g.Beats, g.BPM, priorKey)
	if err != nil || p == nil {
		return nil, err
	}
	return p.PSSI(), nil
}

func (b engineBackend) Cues(ctx context.Context, a *backend.Audio, g *backend.Grid, pssi []byte) ([]backend.Cue, error) {
	e, d, err := b.prepare(a)
	if err != nil {
		return nil, err
	}
	p, err := phrase.ParsePSSI(pssi)
	if err != nil {
		return nil, err
	}
	r, err := e.Cue.Cues(ctx, a.Source, d, g.Beats, p)
	if err != nil || r == nil {
		return nil, err
	}
	return cueRows(r.Rows), nil
}

func (b engineBackend) Waveform(ctx context.Context, a *backend.Audio) (map[string][]byte, error) {
	e, d, err := b.prepare(a)
	if err != nil {
		return nil, err
	}
	r, err := e.Waveform.Waveform(ctx, d)
	if err != nil || r == nil {
		return nil, err
	}
	return r.Tags(), nil
}

func (b engineBackend) Loudness(ctx context.Context, a *backend.Audio) (*loudness.Result, error) {
	e, d, err := b.prepare(a)
	if err != nil {
		return nil, err
	}
	return e.Loudness.Loudness(ctx, d)
}

func (b engineBackend) prepare(a *backend.Audio) (*Engine, *Decoded, error) {
	e, err := b.engine()
	if err != nil {
		return nil, nil, err
	}
	d, err := b.decoded(a)
	return e, d, err
}

func cueRows(rows []cue.Row) []backend.Cue {
	out := make([]backend.Cue, len(rows))
	for i, c := range rows {
		out[i] = backend.Cue{InFrame: c.InFrame, InMpegAbs: c.InMpegAbs, InMpegFrame: c.InMpegFrame, InMsec: c.InMsec, Kind: c.Kind}
	}
	return out
}
