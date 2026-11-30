package analyze

import (
	"encoding/json"
	"reflect"
	"strings"
)

type output struct {
	BPM    float64       `json:"bpm" schema:"tempo in BPM, two decimals (rekordbox's DB BPM)"`
	Beats  [][4]int64    `json:"beats" schema:"beat grid: [beat in bar 1..4, BPM*100, ms, µs] per beat (PQTZ, PQT2)"`
	Cues   []cueOutput   `json:"cues,omitempty" schema:"auto cues (rekordbox's CUE(Auto) hot cues, djmdCue rows)"`
	Key    *keyOutput    `json:"key,omitempty" schema:"musical key"`
	PQT2   []byte        `json:"pqt2,omitempty" schema:"ANLZ PQT2 tag"`
	PQTZ   []byte        `json:"pqtz,omitempty" schema:"ANLZ PQTZ tag"`
	PSSI   []byte        `json:"pssi,omitempty" schema:"ANLZ PSSI tag"`
	Path   string        `json:"path" schema:"the analyzed file"`
	Phrase *phraseOutput `json:"phrase,omitempty" schema:"song structure (PSSI)"`
}

type cueOutput struct {
	InFrame     int `json:"InFrame" schema:"position in 1/150 s units, ms*0.15 truncated"`
	InMpegAbs   int `json:"InMpegAbs" schema:"byte offset of the MPEG frame 8 frames before the cue, from the first audio frame; VBR MP3 only (else 0)"`
	InMpegFrame int `json:"InMpegFrame" schema:"InFrame/2, VBR MP3 only (else 0)"`
	InMsec      int `json:"InMsec" schema:"position in ms"`
	Kind        int `json:"Kind" schema:"hot cue slot: 1, 2, 3, 5 = A-D (rekordbox skips 4)"`
}

type keyOutput struct {
	Code int    `json:"code" schema:"key code 0..23 (0..11 major from A, 12..23 minor)"`
	Name string `json:"name" schema:"key name as rekordbox shows it"`
}

type phraseOutput struct {
	EndBeat int           `json:"end_beat" schema:"last beat of the structure"`
	Entries []phraseEntry `json:"entries" schema:"phrases in order"`
	Mood    int           `json:"mood" schema:"1 high, 2 mid, 3 low"`
}

type phraseEntry struct {
	Beat int `json:"beat" schema:"first beat of the phrase (1-based)"`
	Kind int `json:"kind" schema:"phrase kind, by mood (doc/spec/10-phrase.md)"`
}

func (r Result) MarshalJSON() ([]byte, error) {
	o := output{BPM: float64(r.BPM) / 100, Beats: make([][4]int64, len(r.Beats)), PQT2: r.Tags.PQT2, PQTZ: r.Tags.PQTZ,
		PSSI: r.Tags.PSSI, Path: r.Path}
	for i, b := range r.Beats {
		o.Beats[i] = [4]int64{int64(b.Num), int64(b.BPM), int64(b.Ms), int64(b.Us)}
	}
	for _, c := range r.Cues {
		o.Cues = append(o.Cues, cueOutput(c))
	}
	if r.Key != nil {
		o.Key = &keyOutput{Code: r.Key.Code, Name: r.Key.Name}
	}
	if r.Phrase != nil {
		o.Phrase = &phraseOutput{EndBeat: r.Phrase.EndBeat, Entries: make([]phraseEntry, len(r.Phrase.Entries)), Mood: r.Phrase.Mood}
		for i, e := range r.Phrase.Entries {
			o.Phrase.Entries[i] = phraseEntry(e)
		}
	}
	return json.Marshal(o)
}

func Schema() ([]byte, error) {
	s := schemaOf(reflect.TypeFor[output]())
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["title"] = "deadbea7 analyze output"
	return json.MarshalIndent(s, "", "  ")
}

func schemaOf(t reflect.Type) map[string]any {
	switch t.Kind() {
	case reflect.Pointer:
		return schemaOf(t.Elem())
	case reflect.Struct:
		props := map[string]any{}
		var required []string
		for f := range t.Fields() {
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			p := schemaOf(f.Type)
			p["description"] = f.Tag.Get("schema")
			props[name] = p
			if opts != "omitempty" {
				required = append(required, name)
			}
		}
		return map[string]any{"additionalProperties": false, "properties": props, "required": required, "type": "object"}
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"contentEncoding": "base64", "type": "string"}
		}
		return map[string]any{"items": schemaOf(t.Elem()), "type": "array"}
	case reflect.Array:
		return map[string]any{"items": schemaOf(t.Elem()), "maxItems": t.Len(), "minItems": t.Len(), "type": "array"}
	case reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.String:
		return map[string]any{"type": "string"}
	}
	return map[string]any{"type": "integer"}
}
