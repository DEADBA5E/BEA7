package golden

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"path"
	"sync"
)

const (
	RekordboxVersion = "7.2.14"
	WiredItem        = "The_WIRED_CD_Rip_Sample_Mash_Share-2769"
	WiredURL         = "https://archive.org/download/" + WiredItem + "/"
)

//go:embed wired.json wired collection.json collection stages.json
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

var (
	collection []CollectionTrack
	load       sync.Once
	stages     []Stages
	wired      []Track
)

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
