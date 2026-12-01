package pipeline

import (
	"context"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/m4a"
	"github.com/DEADBA5E/DEADBEA7/engines/go/audio/pcm"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/ba2"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/beatnet"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/dbn"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/focus"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/frontend"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/uba"
	"github.com/DEADBA5E/DEADBEA7/engines/go/cue"
	"github.com/DEADBA5E/DEADBEA7/engines/go/cue/model"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
	"github.com/DEADBA5E/DEADBEA7/engines/go/waveform"
)

type Go struct {
	M4A m4a.Backend

	cueErr  error
	cueOnce sync.Once
	cues    *model.Models
	dbn     *dbn.Model
	model   *beatnet.Model
	pack    *assets.Pack
}

func NewGo(p *assets.Pack) (*Go, error) {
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
	return &Go{M4A: m4a.DefaultBackend(), dbn: d, model: m, pack: p}, nil
}

func (g *Go) Decode(ctx context.Context, path string) (*Decoded, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return Decode(path, g.M4A)
}

func (g *Go) Beats(ctx context.Context, d *Decoded) (*Stages, error) {
	leg, ml := d.Legacy, d.ML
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	acts, err := g.model.Run(frontend.MonoMix(ml.L[start:start+count], ml.R[start:start+count]))
	if err != nil {
		return nil, err
	}
	tb, _ := g.dbn.Track(acts)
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
	return &Stages{Acts: acts, Focus: gb, FocusBPM: fr.BpmX100(), LegacyBPM: bia.BpmX100(), Length: int64(n), MLBPM: mlBPM,
		Offset: off, SR: sr, Window: [2]int{start, count}}, nil
}

func (g *Go) Key(_ context.Context, d *Decoded, beats []grid.DetailedBeatInfo, bpm int32) (*key.Result, error) {
	kb := make([]key.Beat, len(beats))
	for i, b := range beats {
		kb[i] = key.Beat{BeatInBar: int(b.Num), Ms: int(b.Ms), Tempo100: int(b.BPM)}
	}
	leg := d.Legacy
	return key.Analyze(pcm.FromFloat(leg.L, leg.R, leg.Channels, leg.SR), kb, int(bpm))
}

func (g *Go) Phrase(_ context.Context, d *Decoded, beats []grid.DetailedBeatInfo, bpm int32, priorKey int) (*phrase.Result, error) {
	pb := make([]phrase.Beat, len(beats))
	for i, b := range beats {
		pb[i] = phrase.Beat{Ms: int(b.Ms), Num: int(b.Num), Tempo100: int(b.BPM)}
	}
	fl, fr := d.Fed()
	return phrase.Analyze(fl, fr, d.Legacy.SR, pb, int(bpm), priorKey)
}

func (g *Go) Cues(_ context.Context, path string, d *Decoded, beats []grid.DetailedBeatInfo, p *phrase.Result) (*cue.Result, error) {
	m, err := g.cueModels()
	if err != nil {
		return nil, err
	}
	fl, fr := d.Fed()
	in := cue.Input{Grid: make([]cue.BeatRef, len(beats)), L: fl, Path: path, R: fr, SR: d.Legacy.SR}
	for i, b := range beats {
		in.Grid[i] = cue.BeatRef{Ms: int(b.Ms), Num: int(b.Num)}
	}
	in.UsePhrases(p)
	return cue.Analyze(m, in)
}

func (g *Go) Waveform(_ context.Context, d *Decoded) (*waveform.Result, error) {
	l, r := d.Fed()
	return waveform.Analyze(waveform.Input{Channels: d.Legacy.Channels, L: l, R: r, ReaderSR: d.ReaderSR, SR: d.Legacy.SR})
}

func (g *Go) Loudness(_ context.Context, d *Decoded) (*loudness.Result, error) {
	l, r := d.Fed()
	return loudness.Analyze(l, r, d.Legacy.SR)
}

func (g *Go) cueModels() (*model.Models, error) {
	g.cueOnce.Do(func() { g.cues, g.cueErr = model.Open(g.pack.FS, model.Dir) })
	return g.cues, g.cueErr
}
