package backend

import (
	"context"
	"slices"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
)

type Stage int

const (
	Beats Stage = iota + 1
	Key
	Phrase
	Cues
	Waveform
	Loudness
	Decode
)

var (
	AllStages        = []Stage{Beats, Key, Phrase, Cues, Waveform, Loudness}
	ErrUnimplemented = errors.New("backend: stage call not implemented")
)

func (s Stage) String() string {
	switch s {
	case Beats:
		return "beats"
	case Key:
		return "key"
	case Phrase:
		return "phrase"
	case Cues:
		return "cues"
	case Waveform:
		return "waveform"
	case Loudness:
		return "loudness"
	case Decode:
		return "decode"
	}
	return "unknown"
}

func ParseStage(name string) (Stage, error) {
	for _, s := range append(AllStages, Decode) {
		if s.String() == name {
			return s, nil
		}
	}
	return 0, errors.Newf("backend: unknown stage %q", name)
}

type Info struct {
	Calls   []Stage
	Name    string
	Stages  []Stage
	Version string
}

type Request struct {
	BPMRange int
	Path     string
	PriorKey int
	Stages   []Stage
}

func (r *Request) Wants(s Stage) bool { return s == Beats || slices.Contains(r.Stages, s) }

type Cue struct {
	InFrame     int
	InMpegAbs   int
	InMpegFrame int
	InMsec      int
	Kind        int
}

type Result struct {
	BPM      int32
	Beats    []grid.DetailedBeatInfo
	Cues     []Cue
	Key      *int
	Loudness *loudness.Result
	PSSI     []byte
	Waveform map[string][]byte
}

type Backend interface {
	Analyze(ctx context.Context, r *Request) (*Result, error)
	Close() error
	Info(ctx context.Context) (*Info, error)
}

// ! Audio is a decoded track that any backend's stage calls can read: Source is the audio file,
// ! PCM the file Decode wrote in the shared PCM format (pipeline.WritePCM, doc/spec/18-backends.md).
type Audio struct {
	PCM    string
	Source string
}

type Grid struct {
	BPM   int32
	Beats []grid.DetailedBeatInfo
}

// ! Stager is a backend's per-stage calls. Info.Calls lists the ones it implements; the others
// ! return ErrUnimplemented.
type Stager interface {
	Beats(ctx context.Context, a *Audio, bpmRange int) (*Grid, error)
	Cues(ctx context.Context, a *Audio, g *Grid, pssi []byte) ([]Cue, error)
	Decode(ctx context.Context, path, dir string) (*Audio, error)
	Key(ctx context.Context, a *Audio, g *Grid) (*int, error)
	Loudness(ctx context.Context, a *Audio) (*loudness.Result, error)
	Phrase(ctx context.Context, a *Audio, g *Grid, priorKey int) ([]byte, error)
	Release(ctx context.Context, a *Audio) error
	Waveform(ctx context.Context, a *Audio) (map[string][]byte, error)
}
