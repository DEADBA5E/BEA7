package library

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/DEADBA5E/CDB/folder"
	cdb "github.com/DEADBA5E/CDB/v2"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
)

const (
	Imported = "imported"
	Tag      = "tag"
)

type Finding struct {
	BPM      float64 `json:"bpm,omitempty"`
	Current  bool    `json:"current,omitempty"`
	Key      string  `json:"key,omitempty"`
	analysis string
	parts    map[string]string
}

type Comparison struct {
	Findings map[string]Finding `json:"findings"`
	Path     string             `json:"path"`
	Title    string             `json:"title"`
}

// ! Compare lists what is known about each track's tempo and key: from its file's tags (Tag), from each
// ! engine that analyzed it since the file last changed, and from a device import (Imported).
func Compare(ctx context.Context, db cdb.DBTX, scopes []string) ([]Comparison, error) {
	tracks, err := Tracks(ctx, db, scopes)
	if err != nil {
		return nil, err
	}
	at := map[string]*Comparison{}
	out := make([]Comparison, len(tracks))
	for i, t := range tracks {
		out[i] = Comparison{Findings: map[string]Finding{}, Path: t.Path}
		at[t.UUID] = &out[i]
	}
	add := func(query string, args ...any) error {
		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return errors.Wrap(err, "library: compare")
		}
		defer rows.Close()
		for rows.Next() {
			var uuid, title, provider, key, analysis string
			var bpm int64
			var current, imported bool
			if err := rows.Scan(&uuid, &title, &provider, &imported, &bpm, &key, &current, &analysis); err != nil {
				return errors.Wrap(err, "library: compare")
			}
			c := at[uuid]
			if c == nil {
				continue
			}
			c.Title = cmp.Or(title, c.Title)
			name := engineOf(provider, imported)
			if _, ok := c.Findings[name]; !ok && name != "" && (bpm > 0 || key != "") {
				c.Findings[name] = Finding{BPM: float64(bpm) / 100, Current: current, Key: key, analysis: analysis}
			}
		}
		return errors.Wrap(rows.Err(), "library: compare")
	}
	if err := add(`SELECT t.uuid, coalesce(t.title, ''), ?1, 0, coalesce(c.bpm_100, 0), coalesce(c."key", ''), 0, '' FROM tracks t
		LEFT JOIN catalog_tracks c ON c.track_uuid=t.uuid AND c.provider=?2 ORDER BY c.file_path IS NOT t.file_path`, Tag, folder.Provider); err != nil {
		return nil, err
	}
	if err := add(`SELECT t.uuid, '', coalesce(a.provider, ''), a.version IS NULL, coalesce(a.bpm_100, 0), coalesce(a."key", ''), a.selected, a.uuid FROM analyses a
		JOIN tracks t ON t.uuid=a.track_uuid WHERE ` + fresh + ` ORDER BY a.selected DESC, a.uuid DESC`); err != nil {
		return nil, err
	}
	for i := range out {
		if err := out[i].loadParts(ctx, db); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ! loadParts reads the rest of the go and rekordbox analyses of a track that has both, the only ones expected
// ! to be identical.
func (c *Comparison) loadParts(ctx context.Context, db cdb.DBTX) error {
	engines := []string{string(analyze.Go), string(analyze.Rekordbox)}
	for _, name := range engines {
		if c.Findings[name].analysis == "" {
			return nil
		}
	}
	for _, name := range engines {
		f := c.Findings[name]
		var err error
		if f.parts, err = parts(ctx, db, f.analysis); err != nil {
			return err
		}
		c.Findings[name] = f
	}
	return nil
}

func engineOf(provider string, imported bool) string {
	switch {
	case provider == Tag:
		return Tag
	case imported:
		return Imported
	case provider == Provider:
		return "go"
	}
	return strings.TrimPrefix(provider, Provider+"-")
}

func parts(ctx context.Context, db cdb.DBTX, analysis string) (map[string]string, error) {
	out := map[string]string{}
	for name, query := range map[string]string{
		"beats":    "SELECT beats_json FROM beats WHERE analysis_uuid=?",
		"cues":     "SELECT hot_cue, time_ms FROM cues WHERE analysis_uuid=? ORDER BY cue_index",
		"files":    "SELECT kind, data FROM analysis_files WHERE analysis_uuid=? ORDER BY kind",
		"loudness": "SELECT gain, lufs, peak FROM analyses WHERE uuid=?",
		"phrases":  "SELECT beat, kind_code, mood_code, variant_1, variant_2, variant_3 FROM phrases WHERE analysis_uuid=? ORDER BY phrase_index",
	} {
		sum, err := digest(ctx, db, query, analysis)
		if err != nil {
			return nil, errors.Wrapf(err, "library: compare %s", name)
		}
		out[name] = sum
	}
	sum, err := waveformDigest(ctx, db, analysis)
	if err != nil {
		return nil, errors.Wrap(err, "library: compare waveforms")
	}
	out["waveforms"] = sum
	return out, nil
}

// ! waveformDigest is empty when a row can't be unpacked.
func waveformDigest(ctx context.Context, db cdb.DBTX, analysis string) (string, error) {
	rows, err := db.QueryContext(ctx, "SELECT kind, data, data_packed, entry_bytes, entry_count FROM waveforms WHERE analysis_uuid=? ORDER BY kind", analysis)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	h := sha256.New()
	for rows.Next() {
		var kind sql.NullString
		var data, packed []byte
		var entryBytes, entryCount *int64
		if err := rows.Scan(&kind, &data, &packed, &entryBytes, &entryCount); err != nil {
			return "", err
		}
		entries, err := cdb.UnpackWaveform(data, packed, entryBytes, entryCount)
		if err != nil {
			return "", nil
		}
		fmt.Fprintf(h, "%q %d ", kind.String, len(entries))
		h.Write(entries)
	}
	return string(h.Sum(nil)), rows.Err()
}

func digest(ctx context.Context, db cdb.DBTX, query, analysis string) (string, error) {
	rows, err := db.QueryContext(ctx, query, analysis)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for rows.Next() {
		values, into := make([]any, len(columns)), make([]any, len(columns))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return "", err
		}
		for _, v := range values {
			if b, ok := v.([]byte); ok {
				fmt.Fprintf(h, "%d ", len(b))
				h.Write(b)
				continue
			}
			fmt.Fprintf(h, "%T %v\n", v, v)
		}
	}
	return string(h.Sum(nil)), rows.Err()
}

func (f Finding) SameBPM(g Finding) bool { return abs(f.BPM-g.BPM) <= 1 }

func abs(v float64) float64 { return max(v, -v) }

// ! Differences names the parts of two analyses that aren't exactly the same: tempo and key, and the rest for the
// ! go and rekordbox engines. A part either of them can't read is never the same.
func (f Finding) Differences(g Finding) []string {
	var out []string
	if f.BPM != g.BPM {
		out = append(out, "bpm")
	}
	if f.Key != g.Key {
		out = append(out, "key")
	}
	for _, name := range slices.Sorted(maps.Keys(f.parts)) {
		switch {
		case f.parts[name] == "" || g.parts[name] == "":
			out = append(out, "unreadable "+name)
		case f.parts[name] != g.parts[name]:
			out = append(out, name)
		}
	}
	return out
}
