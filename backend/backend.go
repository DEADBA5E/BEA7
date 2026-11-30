package backend

import (
	"context"
	"slices"

	"github.com/DEADBA5E/DEADBEA7/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/loudness"
)

type Stage int

const (
	Beats Stage = iota + 1
	Key
	Phrase
	Cues
	Waveform
	Loudness
)

var AllStages = []Stage{Beats, Key, Phrase, Cues, Waveform, Loudness}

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
	}
	return "unknown"
}

type Info struct {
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
