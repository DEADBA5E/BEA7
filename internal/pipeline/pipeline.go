package pipeline

import (
	"context"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/DEADBA5E/DEADBEA7/internal/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/internal/audio/pcm"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/ba2"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/beatnet"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/dbn"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/focus"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/frontend"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/internal/cue"
	"github.com/DEADBA5E/DEADBEA7/internal/cue/model"
	"github.com/DEADBA5E/DEADBEA7/internal/key"
	"github.com/DEADBA5E/DEADBEA7/internal/phrase"
)

type Options struct {
	BPMRange int
	NoCue    bool
	NoKey    bool
	NoPhrase bool
	PriorKey int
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
	BPM    int32
	Beats  []grid.DetailedBeatInfo
	Cue    *cue.Result
	Key    *key.Result
	Phrase *phrase.Result
	Stages Stages
}

type Engine struct {
	cueErr  error
	cueOnce sync.Once
	cues    *model.Models
	dbn     *dbn.Model
	m4a     m4a.Backend
	model   *beatnet.Model
	mu      sync.Mutex
	pack    *assets.Pack
}

func New(p *assets.Pack) (*Engine, error) {
	t, err := p.Tables()
	if err != nil {
		return nil, err
	}
	d, err := dbn.New(t)
	if err != nil {
		return nil, err
	}
	m, err := beatnet.Load(p.FS, "model8")
	if err != nil {
		return nil, err
	}
	return &Engine{dbn: d, m4a: m4a.DefaultBackend(), model: m, pack: p}, nil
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

func (e *Engine) cueModels() (*model.Models, error) {
	e.cueOnce.Do(func() { e.cues, e.cueErr = model.Open(e.pack.FS, model.Dir) })
	return e.cues, e.cueErr
}

func (e *Engine) File(ctx context.Context, path string, o Options) (*Result, error) {
	d, err := Decode(path, e.m4a)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return e.Analyze(ctx, path, d, o)
}

func (e *Engine) Analyze(ctx context.Context, path string, d *Decoded, o Options) (*Result, error) {
	if o.BPMRange == 0 {
		o.BPMRange = 1
	}
	if o.BPMRange < 1 || o.BPMRange >= len(grid.BPMRangeList) {
		return nil, errors.Newf("pipeline: BPM range index %d, want 1..%d", o.BPMRange, len(grid.BPMRangeList)-1)
	}
	r, err := e.beats(d.Legacy, d.ML, o.BPMRange)
	if err != nil {
		return nil, err
	}
	leg := d.Legacy
	if !o.NoKey {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		kb := make([]key.Beat, len(r.Beats))
		for i, b := range r.Beats {
			kb[i] = key.Beat{BeatInBar: int(b.Num), Ms: int(b.Ms), Tempo100: int(b.BPM)}
		}
		if r.Key, err = key.Analyze(pcm.FromFloat(leg.L, leg.R, leg.Channels, leg.SR), kb, int(r.BPM)); err != nil {
			return nil, errors.Wrap(err, "key")
		}
	}
	if o.NoPhrase && o.NoCue {
		return r, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	fl, fr := cue.Fed(leg.L), cue.Fed(leg.R)
	pb := make([]phrase.Beat, len(r.Beats))
	in := cue.Input{Grid: make([]cue.BeatRef, len(r.Beats)), L: fl, Path: path, R: fr, SR: leg.SR}
	for i, b := range r.Beats {
		pb[i] = phrase.Beat{Ms: int(b.Ms), Num: int(b.Num), Tempo100: int(b.BPM)}
		in.Grid[i] = cue.BeatRef{Ms: int(b.Ms), Num: int(b.Num)}
	}
	pr, err := phrase.Analyze(fl, fr, leg.SR, pb, int(r.BPM), o.PriorKey)
	if err != nil {
		return nil, errors.Wrap(err, "phrase")
	}
	if !o.NoPhrase {
		r.Phrase = pr
	}
	if o.NoCue || pr == nil {
		return r, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m, err := e.cueModels()
	if err != nil {
		return nil, errors.Wrap(err, "cue")
	}
	in.UsePhrases(pr)
	if r.Cue, err = cue.Analyze(m, in); err != nil {
		return nil, errors.Wrap(err, "cue")
	}
	return r, nil
}

func (e *Engine) beats(leg, ml PCM, bpmRange int) (*Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	sr, n := leg.SR, len(leg.L)
	if sr != 44100 && sr != 48000 {
		return nil, errors.Newf("pipeline: sample rate %d is not a decode rate", sr)
	}
	inp, err := ba2.FrontEnd(pcm.Interleave(leg.L, leg.R), int32(sr), ba2.Options{})
	if err != nil {
		return nil, err
	}
	bia := ba2.AnalyzeBeatInfo(inp.Beats, inp.SR, inp.Total, inp.PdataLow, 32)
	if !bia.Written {
		return nil, errors.New("pipeline: the legacy beat analysis found no beats")
	}
	uem, err := ba2.FromEnvelope(inp.UEMEnv, inp.SR, inp.Total)
	if err != nil {
		return nil, err
	}
	beats, err := uem.Analyze(bia.Bpm, append([]ba2.BeatInfo(nil), bia.Beats...), false)
	if err != nil {
		return nil, err
	}
	pos := make([]int32, len(beats))
	for i, b := range beats {
		pos[i] = b.Pos
	}
	off, _ := uba.GetOffsetCalc(pos, bia.Bpm, inp.SR, inp.UBA)
	start, count := frontend.AnalysisWindow(len(ml.L), sr, false, int(off))
	if start < 0 || start+count > len(ml.L) {
		return nil, errors.Newf("pipeline: model window [%d,+%d) outside the %d-sample stream", start, count, len(ml.L))
	}
	acts, err := e.model.Run(frontend.MonoMix(ml.L[start:start+count], ml.R[start:start+count]))
	if err != nil {
		return nil, err
	}
	tb, _ := e.dbn.Track(acts)
	gml, mlBPM := grid.BeatListToBA(grid.AnalyzeResult(tb, int64(count), sr))
	mlb := make([]focus.BABeatInfo, len(gml))
	for i, b := range gml {
		mlb[i] = focus.BABeatInfo{Bpm: b.BPM, NumBar: b.Num, Pos: b.Pos}
	}
	fr := focus.AnalyzeFocus(mlb, bia.BpmX100(), int32(len(pos)), mlBPM, int32(sr), int32(n), off, inp.UBA)
	if fr.Err != nil {
		return nil, fr.Err
	}
	if !fr.Valid {
		return nil, errors.New("pipeline: the Focus refinement gave no result")
	}
	fb := fr.BaBeats()
	gb := make([]grid.BABeatInfo, len(fb))
	for i, b := range fb {
		gb[i] = grid.BABeatInfo{BPM: b.Bpm, Num: b.NumBar, Pos: b.Pos}
	}
	r := &Result{Stages: Stages{Acts: acts, Focus: gb, FocusBPM: fr.BpmX100(), LegacyBPM: bia.BpmX100(), Length: int64(n),
		MLBPM: mlBPM, Offset: off, SR: sr, Window: [2]int{start, count}}}
	r.Beats, r.BPM = r.Stages.Grid(bpmRange)
	return r, nil
}

// ! The BPM range only enters convertToMicrosec (doubling/halving the Focus result), so a grid for
// ! another range needs no re-analysis.
func (s Stages) Grid(bpmRange int) ([]grid.DetailedBeatInfo, int32) {
	return grid.ConvertToMicrosec(s.Focus, s.SR, s.Length, s.FocusBPM, false, bpmRange)
}
