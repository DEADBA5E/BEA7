package analyze

import (
	"bytes"
	"context"
	"math"
	"path/filepath"
	"slices"
	"sync"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
	"github.com/DEADBA5E/DEADBEA7/engines/go/loudness"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
)

type Backend string

const (
	Go        Backend = "go"
	Rekordbox Backend = "rekordbox"
)

var (
	ErrBackend = errors.New("analyze: unknown backend")
	ErrNoBeats = errors.New("analyze: only the go engine analyzes without beats")
)

type Options struct {
	BPMRange   int
	Backend    Backend
	Cache      *backend.Cache
	NoBeats    bool
	NoCue      bool
	NoKey      bool
	NoLoudness bool
	NoPhrase   bool
	NoWaveform bool
	PriorKey   int
	Stages     map[backend.Stage]Backend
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
	if o.NoBeats {
		return withoutBeats(ctx, path, o)
	}
	b, err := o.backend()
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.Wrap(err, "analyze")
	}
	br, err := b.Analyze(ctx, &backend.Request{BPMRange: o.BPMRange, Path: abs, PriorKey: o.PriorKey, Stages: o.stages()})
	if err != nil {
		return nil, err
	}
	return fromBackend(path, br, o)
}

// ! withoutBeats gives the loudness and waveforms alone, which need none of rekordbox's model
// ! weights, so the beat grid and everything read from it (key, phrases, cues) are left out.
func withoutBeats(ctx context.Context, path string, o Options) (*Result, error) {
	if o.Backend != "" && o.Backend != Go || len(o.Stages) > 0 {
		return nil, ErrNoBeats
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.Wrap(err, "analyze")
	}
	pr, err := pipeline.WithoutBeats().File(ctx, abs, pipeline.Options{NoBeats: true, NoLoudness: o.NoLoudness, NoWaveform: o.NoWaveform})
	if err != nil {
		return nil, err
	}
	r := &Result{Path: path}
	if pr.Waveform != nil {
		r.setWaveform(pr.Waveform.Tags())
	}
	if !o.NoLoudness {
		r.Loudness = newLoudness(pr.Loudness)
	}
	return r, nil
}

// ! Weights is nil when the go engine has rekordbox's model weights, which its beat grid needs, and
// ! otherwise says why not (assets.ErrNoAssets when there are none).
func Weights() error {
	_, err := pipeline.Default()
	return err
}

// ! With per-stage backends or a cache, the analysis runs stage by stage (backend.Compose);
// ! otherwise the backend analyzes the whole track in one call.
func (o Options) backend() (backend.Backend, error) {
	def, err := Open(o.Backend)
	if err != nil || len(o.Stages) == 0 && o.Cache == nil {
		return def, err
	}
	use := map[backend.Stage]backend.Backend{}
	for s, name := range o.Stages {
		if use[s], err = Open(name); err != nil {
			return nil, err
		}
	}
	return backend.Compose(def, use, o.Cache), nil
}

func (o Options) stages() []backend.Stage {
	s := []backend.Stage{backend.Beats}
	for _, st := range []struct {
		off   bool
		stage backend.Stage
	}{{o.NoKey, backend.Key}, {o.NoPhrase, backend.Phrase}, {o.NoCue, backend.Cues}, {o.NoWaveform, backend.Waveform},
		{o.NoLoudness, backend.Loudness}} {
		if !st.off {
			s = append(s, st.stage)
		}
	}
	return s
}

var (
	opened   = map[Backend]backend.Backend{}
	openedMu sync.Mutex
)

// ! Open returns the backend's shared instance, starting a plugin's process on first use; Close
// ! stops them.
func Open(name Backend) (backend.Backend, error) {
	if name == "" {
		name = Go
	}
	openedMu.Lock()
	defer openedMu.Unlock()
	if b := opened[name]; b != nil {
		return b, nil
	}
	var b backend.Backend
	if name == Go {
		b = pipeline.DefaultBackend()
	} else {
		path, err := plugin.Find(string(name))
		if err != nil {
			return nil, errors.Mark(err, ErrBackend)
		}
		if b, err = plugin.Open(path); err != nil {
			return nil, err
		}
	}
	opened[name] = b
	return b, nil
}

func Close() error {
	openedMu.Lock()
	defer openedMu.Unlock()
	var errs []error
	for name, b := range opened {
		errs = append(errs, b.Close())
		delete(opened, name)
	}
	return errors.Join(errs...)
}

func fromBackend(path string, br *backend.Result, o Options) (*Result, error) {
	r := newResult(path, br.BPM, br.Beats)
	if br.Key != nil && !o.NoKey {
		if *br.Key < 0 || *br.Key > 23 {
			return nil, errors.Newf("analyze: key code %d, want 0..23", *br.Key)
		}
		r.Key = &Key{Code: *br.Key, Name: key.Name(*br.Key)}
	}
	if br.PSSI != nil && !o.NoPhrase {
		p, err := phrase.ParsePSSI(br.PSSI)
		if err != nil {
			return nil, err
		}
		r.setPhrase(p)
		r.Tags.PSSI = br.PSSI
	}
	if !o.NoCue {
		for _, c := range br.Cues {
			r.Cues = append(r.Cues, Cue(c))
		}
	}
	if !o.NoWaveform {
		r.setWaveform(br.Waveform)
	}
	if !o.NoLoudness {
		r.Loudness = newLoudness(br.Loudness)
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
