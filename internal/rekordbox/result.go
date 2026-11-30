package rekordbox

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/DEADBA5E/DEADBEA7/internal/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/internal/phrase"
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
	PSSI           []byte
	PhraseState    int
	SampleRate     int
	Timings        Timings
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
	PSSI        string             `json:"pssi"`
	PhraseState int                `json:"phrase_state"`
	SR          int                `json:"sr"`
	Time        map[string]float64 `json:"time"`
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
	r.Beats = make([]grid.DetailedBeatInfo, len(o.Beats))
	for i, b := range o.Beats {
		if b[0] > 0xffff || b[1] > 0xffff || b[3] > 999 {
			return nil, errors.Newf("rekordbox: beat %d out of range: %v", i, b)
		}
		r.Beats[i] = grid.DetailedBeatInfo{BPM: uint16(b[1]), Frac: uint16(b[3]), Ms: b[2], Num: uint16(b[0])}
	}
	return r, nil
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
