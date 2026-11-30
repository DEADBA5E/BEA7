package rekordbox

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"

	"github.com/DEADBA5E/DEADBEA7/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/loudness"
	"github.com/DEADBA5E/DEADBEA7/phrase"
	"github.com/cockroachdb/errors"
)

const DefaultApp = "/Applications/rekordbox 7/rekordbox.app"

var (
	ErrUnsupported = errors.New("rekordbox: the rekordbox backend runs only on macOS arm64")
	ErrVersion     = errors.New("rekordbox: unverified rekordbox version")
)

type Options struct {
	BPMRange int
	NoCue    bool
	NoKey    bool
	NoPhrase bool
	NoWave   bool
	PriorKey int
}

type Cue struct {
	InFrame     int `json:"InFrame"`
	InMpegAbs   int `json:"InMpegAbs"`
	InMpegFrame int `json:"InMpegFrame"`
	InMsec      int `json:"InMsec"`
	Kind        int `json:"Kind"`
}

type Timings struct {
	Beat   time.Duration
	Cue    time.Duration
	Decode time.Duration
	Feed   time.Duration
	Key    time.Duration
	Load   time.Duration
	Phrase time.Duration
	Total  time.Duration
}

type Result struct {
	BPM            int32
	Beats          []grid.DetailedBeatInfo
	BitRate        int
	Channels       int
	Cues           []Cue
	FileSampleRate int
	Key            int
	KeyName        string
	LegacyBPM      int32
	Length         int
	Loudness       *loudness.Result
	PSSI           []byte
	PhraseState    int
	SampleRate     int
	Timings        Timings
	Waveform       map[string][]byte
}

type output struct {
	BPM         int32              `json:"bpm"`
	Beats       [][4]uint32        `json:"beats"`
	BitRate     int                `json:"bitrate"`
	Channels    int                `json:"channels"`
	Cues        []Cue              `json:"cues"`
	FileSR      int                `json:"file_sr"`
	Key         int                `json:"key"`
	KeyName     string             `json:"key_name"`
	LegacyBPM   int32              `json:"legacy_bpm"`
	Length      int                `json:"length"`
	Loudness    *loudnessOutput    `json:"loudness"`
	PSSI        string             `json:"pssi"`
	PWAV        string             `json:"pwav"`
	PWV2        string             `json:"pwv2"`
	PWV3        string             `json:"pwv3"`
	PWV4        string             `json:"pwv4"`
	PWV5        string             `json:"pwv5"`
	PWV6        string             `json:"pwv6"`
	PWV7        string             `json:"pwv7"`
	PWVC        string             `json:"pwvc"`
	PhraseState int                `json:"phrase_state"`
	SR          int                `json:"sr"`
	Time        map[string]float64 `json:"time"`
}

type loudnessOutput struct {
	AutoGainDB string `json:"auto_gain_db"`
	Gain       string `json:"gain"`
	LUFS       string `json:"lufs"`
	Peak       string `json:"peak"`
	SamplePeak string `json:"sample_peak"`
}

func ParseOutput(b []byte) (*Result, error) {
	var o output
	if err := json.Unmarshal(b, &o); err != nil {
		return nil, errors.Wrap(err, "rekordbox: parse driver output")
	}
	if o.SR == 0 || len(o.Beats) == 0 {
		return nil, errors.New("rekordbox: driver output has no sample rate or beat grid")
	}
	pssi, err := hex.DecodeString(o.PSSI)
	if err != nil {
		return nil, errors.Wrap(err, "rekordbox: PSSI is not hex")
	}
	if len(pssi) == 0 {
		pssi = nil
	}
	r := &Result{
		BPM:            o.BPM,
		BitRate:        o.BitRate,
		Channels:       o.Channels,
		Cues:           o.Cues,
		FileSampleRate: o.FileSR,
		Key:            o.Key,
		KeyName:        o.KeyName,
		LegacyBPM:      o.LegacyBPM,
		Length:         o.Length,
		PSSI:           pssi,
		PhraseState:    o.PhraseState,
		SampleRate:     o.SR,
		Timings:        timings(o.Time),
	}
	if r.Waveform, err = o.waveform(); err != nil {
		return nil, err
	}
	if r.Loudness, err = o.Loudness.parse(); err != nil {
		return nil, err
	}
	r.Beats = make([]grid.DetailedBeatInfo, len(o.Beats))
	for i, b := range o.Beats {
		if b[0] > 0xffff || b[1] > 0xffff || b[3] > 999 {
			return nil, errors.Newf("rekordbox: beat %d out of range: %v", i, b)
		}
		r.Beats[i] = grid.DetailedBeatInfo{BPM: uint16(b[1]), Frac: uint16(b[3]), Ms: b[2], Num: uint16(b[0])}
	}
	return r, nil
}

func (o *output) waveform() (map[string][]byte, error) {
	w := map[string][]byte{}
	for name, h := range map[string]string{"PWAV": o.PWAV, "PWV2": o.PWV2, "PWV3": o.PWV3, "PWV4": o.PWV4, "PWV5": o.PWV5,
		"PWV6": o.PWV6, "PWV7": o.PWV7, "PWVC": o.PWVC} {
		if h == "" {
			continue
		}
		b, err := hex.DecodeString(h)
		if err != nil {
			return nil, errors.Wrapf(err, "rekordbox: %s is not hex", name)
		}
		w[name] = b
	}
	if len(w) == 0 {
		return nil, nil
	}
	return w, nil
}

func (l *loudnessOutput) parse() (*loudness.Result, error) {
	if l == nil {
		return nil, nil
	}
	var v [5]float64
	for i, s := range []string{l.AutoGainDB, l.Gain, l.LUFS, l.Peak, l.SamplePeak} {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, errors.Wrap(err, "rekordbox: loudness")
		}
		v[i] = f
	}
	return &loudness.Result{AutoGainDB: v[0], Gain: float32(v[1]), LUFS: v[2], Peak: float32(v[3]), SamplePeak: v[4]}, nil
}

func timings(t map[string]float64) Timings {
	d := func(k string) time.Duration { return time.Duration(t[k] * float64(time.Second)) }
	return Timings{
		Beat:   d("beat"),
		Cue:    d("cue"),
		Decode: d("decode"),
		Feed:   d("feed"),
		Key:    d("key"),
		Load:   d("load"),
		Phrase: d("phrase"),
		Total:  d("total"),
	}
}

func (r *Result) PQTZ() []byte { return grid.PQTZTag(r.Beats) }

func (r *Result) Phrase() (*phrase.Result, error) {
	if r.PSSI == nil {
		return nil, nil
	}
	return ParsePSSI(r.PSSI)
}

func ParsePSSI(b []byte) (*phrase.Result, error) {
	be := binary.BigEndian
	if len(b) < 0x20 || string(b[:4]) != "PSSI" {
		return nil, errors.New("rekordbox: not a PSSI tag")
	}
	n := int(be.Uint16(b[0x10:]))
	if int(be.Uint32(b[8:])) != len(b) || len(b) != 0x20+24*n || be.Uint32(b[12:]) != 24 {
		return nil, errors.Newf("rekordbox: PSSI tag of %d bytes does not hold %d entries", len(b), n)
	}
	r := &phrase.Result{
		EndBeat:  int(be.Uint16(b[0x1a:])),
		Header1C: int(b[0x1c]),
		Header1D: int(b[0x1d]),
		Mood:     int(be.Uint16(b[0x12:])),
		Phrases:  make([]phrase.Phrase, n),
	}
	for i := range r.Phrases {
		e := b[0x20+24*i:]
		f := func(k int) int { return int(be.Uint16(e[2*k:])) }
		r.Phrases[i] = phrase.Phrase{
			Aori:    f(9),
			Beat:    f(1),
			Beat4:   f(3),
			FillIn:  f(10),
			FillPos: f(11),
			Judge:   f(5),
			Kind:    f(2),
			Moriage: f(4),
			Pos16:   f(8),
			Pos4:    f(6),
			Pos8:    f(7),
		}
	}
	return r, nil
}
