package pipeline

import (
	"context"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/cue"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

type Options struct {
	BPMRange   int
	NoBeats    bool
	NoCue      bool
	NoKey      bool
	NoLoudness bool
	NoPhrase   bool
	NoWaveform bool
	PriorKey   int
}

type Stages struct {
	Acts      []float32
	Focus     []grid.BABeatInfo
	FocusBPM  int32
	LegacyBPM int32
	Length    int64
	MLBPM     int32
	Offset    int32
	SR        int
	Window    [2]int
}

type Result struct {
	BPM      int32
	Beats    []grid.DetailedBeatInfo
	Cue      *cue.Result
	Key      *key.Result
	Loudness *loudness.Result
	Phrase   *phrase.Result
	Stages   Stages
	Waveform *waveform.Result
}

type Decoder interface {
	Decode(ctx context.Context, path string) (*Decoded, error)
}

type BeatAnalyzer interface {
	Beats(ctx context.Context, d *Decoded) (*Stages, error)
}

type KeyAnalyzer interface {
	Key(ctx context.Context, d *Decoded, beats []grid.DetailedBeatInfo, bpm int32) (*key.Result, error)
}

type PhraseAnalyzer interface {
	Phrase(ctx context.Context, d *Decoded, beats []grid.DetailedBeatInfo, bpm int32, priorKey int) (*phrase.Result, error)
}

type CueAnalyzer interface {
	Cues(ctx context.Context, path string, d *Decoded, beats []grid.DetailedBeatInfo, p *phrase.Result) (*cue.Result, error)
}

type WaveformAnalyzer interface {
	Waveform(ctx context.Context, d *Decoded) (*waveform.Result, error)
}

type LoudnessAnalyzer interface {
	Loudness(ctx context.Context, d *Decoded) (*loudness.Result, error)
}

type Engine struct {
	Beat     BeatAnalyzer
	Cue      CueAnalyzer
	Decoder  Decoder
	Key      KeyAnalyzer
	Loudness LoudnessAnalyzer
	Phrase   PhraseAnalyzer
	Waveform WaveformAnalyzer
}

func New(p *assets.Pack) (*Engine, error) {
	g, err := NewGo(p)
	if err != nil {
		return nil, err
	}
	return &Engine{Beat: g, Cue: g, Decoder: g, Key: g, Loudness: g, Phrase: g, Waveform: g}, nil
}

var (
	defaultEngine *Engine
	defaultErr    error
	defaultOnce   sync.Once
)

func Default() (*Engine, error) {
	defaultOnce.Do(func() {
		p, err := assets.Open()
		if err != nil {
			defaultErr = err
			return
		}
		defaultEngine, defaultErr = New(p)
	})
	return defaultEngine, defaultErr
}

// ! WithoutBeats decodes and measures loudness and waveforms, which need no rekordbox assets; it
// ! analyzes only with Options.NoBeats.
func WithoutBeats() *Engine {
	g := &Go{M4A: m4a.DefaultBackend()}
	return &Engine{Decoder: g, Loudness: g, Waveform: g}
}

func (e *Engine) File(ctx context.Context, path string, o Options) (*Result, error) {
	d, err := e.Decoder.Decode(ctx, path)
	if err != nil {
		return nil, err
	}
	r, err := e.Analyze(ctx, path, d, o)
	if o.NoBeats {
		d.release()
	}
	return r, err
}

func (e *Engine) Analyze(ctx context.Context, path string, d *Decoded, o Options) (*Result, error) {
	if o.BPMRange == 0 {
		o.BPMRange = 1
	}
	if o.BPMRange < 1 || o.BPMRange >= len(grid.BPMRangeList) {
		return nil, errors.Newf("pipeline: BPM range index %d, want 1..%d", o.BPMRange, len(grid.BPMRangeList)-1)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r := &Result{}
	var wg sync.WaitGroup
	var waveErr, loudErr, keyErr error
	if !o.NoWaveform {
		wg.Go(func() { waveErr = safely(func() (err error) { r.Waveform, err = e.Waveform.Waveform(ctx, d); return }) })
	}
	if !o.NoLoudness {
		wg.Go(func() { loudErr = safely(func() (err error) { r.Loudness, err = e.Loudness.Loudness(ctx, d); return }) })
	}
	if o.NoBeats {
		wg.Wait()
		return r, errors.CombineErrors(errors.Wrap(waveErr, "waveform"), errors.Wrap(loudErr, "loudness"))
	}
	s, err := e.Beat.Beats(ctx, d)
	if err != nil {
		wg.Wait()
		return nil, err
	}
	r.Stages = *s
	r.Beats, r.BPM = s.Grid(o.BPMRange)
	if !o.NoKey {
		wg.Go(func() {
			if keyErr = ctx.Err(); keyErr == nil {
				keyErr = safely(func() (err error) { r.Key, err = e.Key.Key(ctx, d, r.Beats, r.BPM); return })
			}
		})
	}
	err = e.structure(ctx, path, d, r, o)
	wg.Wait()
	if keyErr != nil {
		return nil, errors.Wrap(keyErr, "key")
	}
	if waveErr != nil {
		return nil, errors.Wrap(waveErr, "waveform")
	}
	if loudErr != nil {
		return nil, errors.Wrap(loudErr, "loudness")
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// ! ErrCrash marks a stage that panicked in one of the goroutines Analyze runs stages in, where no
// ! caller's recover reaches.
var ErrCrash = errors.New("crash")

func safely(f func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.Mark(errors.Newf("panic: %v", r), ErrCrash)
		}
	}()
	return f()
}

func (e *Engine) structure(ctx context.Context, path string, d *Decoded, r *Result, o Options) error {
	if o.NoPhrase && o.NoCue {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p, err := e.Phrase.Phrase(ctx, d, r.Beats, r.BPM, o.PriorKey)
	if err != nil {
		return errors.Wrap(err, "phrase")
	}
	if !o.NoPhrase {
		r.Phrase = p
	}
	if o.NoCue || p == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.Cue, err = e.Cue.Cues(ctx, path, d, r.Beats, p); err != nil {
		return errors.Wrap(err, "cue")
	}
	return nil
}

// ! The BPM range only enters convertToMicrosec (doubling/halving the Focus result), so a grid for
// ! another range needs no re-analysis.
func (s Stages) Grid(bpmRange int) ([]grid.DetailedBeatInfo, int32) {
	return grid.ConvertToMicrosec(s.Focus, s.SR, s.Length, s.FocusBPM, false, bpmRange)
}
