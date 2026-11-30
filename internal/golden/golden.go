package golden

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"path"
	"strconv"
	"sync"
)

const (
	RekordboxVersion = "7.2.14"
	WiredItem        = "The_WIRED_CD_Rip_Sample_Mash_Share-2769"
	WiredURL         = "https://archive.org/download/" + WiredItem + "/"
)

//go:embed wired.json wired collection.json collection stages.json wave.json
var files embed.FS

type Cue struct {
	InFrame     int
	InMpegAbs   int
	InMpegFrame int
	InMsec      int
	Kind        int
}

func (c *Cue) UnmarshalJSON(b []byte) error {
	var v [5]int
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*c = Cue{InFrame: v[2], InMpegAbs: v[4], InMpegFrame: v[3], InMsec: v[1], Kind: v[0]}
	return nil
}

type Track struct {
	BPM    int32  `json:"bpm"`
	Cues   []Cue  `json:"cues"`
	DBKey  string `json:"db_key"`
	File   string `json:"file"`
	ID     string `json:"id"`
	Key    string `json:"key"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

func (t Track) Tag(name string) []byte { return read(path.Join("wired", t.ID, name)) }

func (t Track) PQTZDigest() string { return Digest(t.Tag("PQTZ")) }

func (t Track) PSSIDigest() string { return Digest(MaskPSSI(t.Tag("PSSI"))) }

type CollectionTrack struct {
	BPM       int32      `json:"bpm"`
	Cause     string     `json:"cause"`
	Focus     [][3]int32 `json:"focus"`
	FocusBPM  int32      `json:"focus_bpm"`
	ID        string     `json:"id"`
	LegacyBPM int32      `json:"legacy_bpm"`
	MLBPM     int32      `json:"ml_bpm"`
	Offset    int32      `json:"offset"`
	Range     int        `json:"range"`
	SHA256    string     `json:"sha256"`
	Size      int64      `json:"size"`
}

func (t CollectionTrack) PQTZ() []byte { return read(path.Join("collection", t.ID, "PQTZ")) }

type Stages struct {
	Acts      string `json:"acts"`
	CueScores string `json:"cue_scores"`
	Focus     string `json:"focus"`
	FocusBPM  int32  `json:"focus_bpm"`
	ID        string `json:"id"`
	LegacyBPM int32  `json:"legacy_bpm"`
	MLBPM     int32  `json:"ml_bpm"`
	Offset    int32  `json:"offset"`
	PCM       string `json:"pcm"`
	Samples   int    `json:"samples"`
	Window    [2]int `json:"window"`
}

type Loudness struct {
	AutoGainDB float64
	Gain       float64
	LUFS       float64
	Peak       float64
	SamplePeak float64
}

func (l *Loudness) UnmarshalJSON(b []byte) error {
	var v struct {
		AutoGainDB string `json:"auto_gain_db"`
		Gain       string `json:"gain"`
		LUFS       string `json:"lufs"`
		Peak       string `json:"peak"`
		SamplePeak string `json:"sample_peak"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	for _, f := range []struct {
		dst *float64
		s   string
	}{{&l.AutoGainDB, v.AutoGainDB}, {&l.Gain, v.Gain}, {&l.LUFS, v.LUFS}, {&l.Peak, v.Peak}, {&l.SamplePeak, v.SamplePeak}} {
		x, err := strconv.ParseFloat(f.s, 64)
		if err != nil {
			return err
		}
		*f.dst = x
	}
	return nil
}

type Wave struct {
	ID       string            `json:"id"`
	Loudness Loudness          `json:"loudness"`
	Tags     map[string]string `json:"tags"`
}

var (
	collection []CollectionTrack
	load       sync.Once
	stages     []Stages
	waves      []Wave
	wired      []Track
)

func WiredWave(id string) (Wave, bool) {
	load.Do(parse)
	for _, w := range waves {
		if w.ID == id {
			return w, true
		}
	}
	return Wave{}, false
}

func WiredStages(id string) (Stages, bool) {
	load.Do(parse)
	for _, s := range stages {
		if s.ID == id {
			return s, true
		}
	}
	return Stages{}, false
}

func Wired() []Track {
	load.Do(parse)
	return wired
}

func Collection() []CollectionTrack {
	load.Do(parse)
	return collection
}

func WiredTrack(id string) (Track, bool) {
	for _, t := range Wired() {
		if t.ID == id {
			return t, true
		}
	}
	return Track{}, false
}

func parse() {
	if err := json.Unmarshal(read("wired.json"), &wired); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(read("collection.json"), &collection); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(read("stages.json"), &stages); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(read("wave.json"), &waves); err != nil {
		panic(err)
	}
}

func read(name string) []byte {
	b, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}

// ! PSSI header byte 0x1d is the key the track had before the analysis (rekordbox's prior DB
// ! key), not something the audio determines; comparisons against the app's files zero it.
func MaskPSSI(b []byte) []byte {
	b = bytes.Clone(b)
	if len(b) > 0x1d {
		b[0x1d] = 0
	}
	return b
}

func Digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
