package analyze

import (
	"bytes"
	"context"
	"math"
	"slices"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/key"
	"github.com/DEADBA5E/DEADBEA7/loudness"
	"github.com/DEADBA5E/DEADBEA7/phrase"
	"github.com/DEADBA5E/DEADBEA7/pipeline"
	"github.com/DEADBA5E/DEADBEA7/rekordbox"
)

type Backend string

const (
	Go        Backend = "go"
	Rekordbox Backend = "rekordbox"
)

var ErrBackend = errors.New("analyze: unknown backend")

type Options struct {
	BPMRange   int
	Backend    Backend
	NoCue      bool
	NoKey      bool
	NoLoudness bool
	NoPhrase   bool
	NoWaveform bool
	PriorKey   int
}

type Beat struct {
	BPM uint16
	Ms  uint32
	Num uint16
	Us  int64
}

type Key struct {
	Code int
	Name string
}

type PhraseEntry struct {
	Beat int
	Kind int
}

type Phrase struct {
	EndBeat int
	Entries []PhraseEntry
	Mood    int
}

type Cue struct {
	InFrame     int
	InMpegAbs   int
	InMpegFrame int
	InMsec      int
	Kind        int
}

type Tags struct {
	PQT2 []byte
	PQTZ []byte
	PSSI []byte
	PWAV []byte
	PWV2 []byte
	PWV3 []byte
	PWV4 []byte
	PWV5 []byte
	PWV6 []byte
	PWV7 []byte
	PWVC []byte
}

type Loudness struct {
	AutoGainDB float64
	Gain       float32
	LUFS       float64
	Peak       float32
	SamplePeak float64
}

type Result struct {
	BPM      int32
	Beats    []Beat
	Cues     []Cue
	Key      *Key
	Loudness *Loudness
	Path     string
	Phrase   *Phrase
	Tags     Tags
}

func File(ctx context.Context, path string, o Options) (*Result, error) {
	switch o.Backend {
	case Go, "":
		return goFile(ctx, path, o)
	case Rekordbox:
		return rekordboxFile(ctx, path, o)
	}
	return nil, errors.Wrapf(ErrBackend, "%q", o.Backend)
}

func goFile(ctx context.Context, path string, o Options) (*Result, error) {
	e, err := pipeline.Default()
	if err != nil {
		return nil, err
	}
	pr, err := e.File(ctx, path, pipeline.Options{BPMRange: o.BPMRange, NoCue: o.NoCue, NoKey: o.NoKey, NoLoudness: o.NoLoudness,
		NoPhrase: o.NoPhrase, NoWaveform: o.NoWaveform, PriorKey: o.PriorKey})
	if err != nil {
		return nil, err
	}
	r := newResult(path, pr.BPM, pr.Beats)
	if pr.Key != nil {
		r.Key = &Key{Code: pr.Key.Key, Name: key.Name(pr.Key.Key)}
	}
	if pr.Phrase != nil {
		r.setPhrase(pr.Phrase)
	}
	if pr.Waveform != nil {
		r.setWaveform(pr.Waveform.Tags())
	}
	r.Loudness = newLoudness(pr.Loudness)
	if pr.Cue != nil {
		for _, c := range pr.Cue.Rows {
			r.Cues = append(r.Cues, Cue{InFrame: c.InFrame, InMpegAbs: c.InMpegAbs, InMpegFrame: c.InMpegFrame, InMsec: c.InMsec, Kind: c.Kind})
		}
	}
	return r, nil
}

func rekordboxFile(ctx context.Context, path string, o Options) (*Result, error) {
	rr, err := rekordbox.Analyze(ctx, path, rekordbox.Options{BPMRange: o.BPMRange, NoCue: o.NoCue, NoKey: o.NoKey,
		NoPhrase: o.NoPhrase, NoWave: o.NoWaveform && o.NoLoudness, PriorKey: o.PriorKey})
	if err != nil {
		return nil, err
	}
	r := newResult(path, rr.BPM, rr.Beats)
	if rr.Key >= 0 {
		r.Key = &Key{Code: rr.Key, Name: key.Name(rr.Key)}
	}
	p, err := rr.Phrase()
	if err != nil {
		return nil, err
	}
	if p != nil {
		r.setPhrase(p)
		r.Tags.PSSI = rr.PSSI
	}
	for _, c := range rr.Cues {
		r.Cues = append(r.Cues, Cue(c))
	}
	if !o.NoWaveform {
		r.setWaveform(rr.Waveform)
	}
	if !o.NoLoudness {
		r.Loudness = newLoudness(rr.Loudness)
	}
	return r, nil
}

func newResult(path string, bpm int32, beats []grid.DetailedBeatInfo) *Result {
	r := &Result{BPM: bpm, Beats: make([]Beat, len(beats)), Path: path,
		Tags: Tags{PQT2: grid.PQT2Tag(beats, 1, 0, 0), PQTZ: grid.PQTZTag(beats)}}
	for i, b := range beats {
		r.Beats[i] = Beat{BPM: b.BPM, Ms: b.Ms, Num: b.Num, Us: b.Us()}
	}
	return r
}

func (r *Result) setPhrase(p *phrase.Result) {
	r.Phrase = &Phrase{EndBeat: p.EndBeat, Entries: make([]PhraseEntry, len(p.Phrases)), Mood: p.Mood}
	for i, e := range p.Phrases {
		r.Phrase.Entries[i] = PhraseEntry{Beat: e.Beat, Kind: e.Kind}
	}
	r.Tags.PSSI = p.PSSI()
}

// ! Silence (no gating block above -70 LUFS) gives -Inf LUFS and an infinite gain, which JSON cannot
// ! hold: such a track reports no loudness.
func newLoudness(l *loudness.Result) *Loudness {
	if l == nil || math.IsInf(l.LUFS, 0) || math.IsNaN(l.LUFS) {
		return nil
	}
	return &Loudness{AutoGainDB: l.AutoGainDB, Gain: l.Gain, LUFS: l.LUFS, Peak: l.Peak, SamplePeak: l.SamplePeak}
}

func (r *Result) setWaveform(t map[string][]byte) {
	r.Tags.PWAV, r.Tags.PWV2, r.Tags.PWV3, r.Tags.PWV4 = t["PWAV"], t["PWV2"], t["PWV3"], t["PWV4"]
	r.Tags.PWV5, r.Tags.PWV6, r.Tags.PWV7, r.Tags.PWVC = t["PWV5"], t["PWV6"], t["PWV7"], t["PWVC"]
}

func Compare(a, b *Result) map[string]bool {
	return map[string]bool{
		"beats":    slices.Equal(a.Beats, b.Beats),
		"bpm":      a.BPM == b.BPM,
		"cues":     slices.Equal(a.Cues, b.Cues),
		"key":      (a.Key == nil) == (b.Key == nil) && (a.Key == nil || *a.Key == *b.Key),
		"loudness": (a.Loudness == nil) == (b.Loudness == nil) && (a.Loudness == nil || *a.Loudness == *b.Loudness),
		"phrase": (a.Phrase == nil) == (b.Phrase == nil) && (a.Phrase == nil || a.Phrase.EndBeat == b.Phrase.EndBeat &&
			a.Phrase.Mood == b.Phrase.Mood && slices.Equal(a.Phrase.Entries, b.Phrase.Entries)),
		"pqt2": bytes.Equal(a.Tags.PQT2, b.Tags.PQT2),
		"pqtz": bytes.Equal(a.Tags.PQTZ, b.Tags.PQTZ),
		"pssi": bytes.Equal(a.Tags.PSSI, b.Tags.PSSI),
		"pwav": bytes.Equal(a.Tags.PWAV, b.Tags.PWAV),
		"pwv2": bytes.Equal(a.Tags.PWV2, b.Tags.PWV2),
		"pwv3": bytes.Equal(a.Tags.PWV3, b.Tags.PWV3),
		"pwv4": bytes.Equal(a.Tags.PWV4, b.Tags.PWV4),
		"pwv5": bytes.Equal(a.Tags.PWV5, b.Tags.PWV5),
		"pwv6": bytes.Equal(a.Tags.PWV6, b.Tags.PWV6),
		"pwv7": bytes.Equal(a.Tags.PWV7, b.Tags.PWV7),
		"pwvc": bytes.Equal(a.Tags.PWVC, b.Tags.PWVC),
	}
}
