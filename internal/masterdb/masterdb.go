package masterdb

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"

	"github.com/cockroachdb/errors"
	_ "modernc.org/sqlite"
)

const DefaultPath = "Library/Pioneer/rekordbox/master.db"

type Cue struct {
	InFrame     int
	InMpegAbs   int
	InMpegFrame int
	InMsec      int
	Kind        int
}

type Track struct {
	AnalysisPath string
	BPM          int32
	Cues         []Cue
	ID           string
	Key          string
	Path         string
}

type Library struct {
	db  *sql.DB
	dir string
}

func Open(path string) (*Library, error) {
	enc, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Wrap(err, "masterdb")
	}
	wal, err := os.ReadFile(path + "-wal")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.Wrap(err, "masterdb")
	}
	plain, err := decryptFile(enc, wal, Key)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "deadbea7-masterdb-")
	if err != nil {
		return nil, errors.Wrap(err, "masterdb")
	}
	file := filepath.Join(dir, "master.db")
	if err := os.WriteFile(file, plain, 0o600); err != nil {
		os.RemoveAll(dir)
		return nil, errors.Wrap(err, "masterdb")
	}
	l, err := openPlain(file)
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	l.dir = dir
	return l, nil
}

func openPlain(file string) (*Library, error) {
	db, err := sql.Open("sqlite", "file:"+file+"?mode=ro")
	if err != nil {
		return nil, errors.Wrap(err, "masterdb")
	}
	return &Library{db: db}, nil
}

func (l *Library) Close() error {
	err := l.db.Close()
	if l.dir != "" {
		err = errors.CombineErrors(err, os.RemoveAll(l.dir))
	}
	return err
}

func (l *Library) Tracks() ([]Track, error) {
	rows, err := l.db.Query(`SELECT c.ID, COALESCE(c.FolderPath, ''), COALESCE(c.BPM, 0), COALESCE(c.AnalysisDataPath, ''),
		COALESCE(k.ScaleName, '') FROM djmdContent c LEFT JOIN djmdKey k ON k.ID = c.KeyID AND COALESCE(k.rb_local_deleted, 0) = 0
		WHERE COALESCE(c.rb_local_deleted, 0) = 0 ORDER BY c.ID`)
	if err != nil {
		return nil, errors.Wrap(err, "masterdb: tracks")
	}
	defer rows.Close()
	var out []Track
	byID := map[string]int{}
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.Path, &t.BPM, &t.AnalysisPath, &t.Key); err != nil {
			return nil, errors.Wrap(err, "masterdb: tracks")
		}
		byID[t.ID] = len(out)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(err, "masterdb: tracks")
	}
	return out, l.autoCues(out, byID)
}

// ! Every analysis run appends one generation of auto cues (Kinds 1,2,3,5, then 6..9, ...;
// ! doc/spec/11-autocue.md §7); a track's current auto cues are its newest generation.
func (l *Library) autoCues(tracks []Track, byID map[string]int) error {
	rows, err := l.db.Query(`SELECT ContentID, Kind, InMsec, InFrame, InMpegFrame, InMpegAbs, created_at FROM djmdCue
		WHERE Comment = 'CUE(Auto)' AND COALESCE(rb_local_deleted, 0) = 0 ORDER BY ContentID, created_at, Kind`)
	if err != nil {
		return errors.Wrap(err, "masterdb: cues")
	}
	defer rows.Close()
	last := map[string]time.Time{}
	for rows.Next() {
		var id, created string
		var c Cue
		if err := rows.Scan(&id, &c.Kind, &c.InMsec, &c.InFrame, &c.InMpegFrame, &c.InMpegAbs, &created); err != nil {
			return errors.Wrap(err, "masterdb: cues")
		}
		i, ok := byID[id]
		if !ok {
			continue
		}
		at, err := time.Parse("2006-01-02 15:04:05.000 -07:00", created)
		if err != nil {
			return errors.Wrapf(err, "masterdb: cue of track %s", id)
		}
		if at.Sub(last[id]) > time.Second {
			tracks[i].Cues = nil
		}
		last[id] = at
		tracks[i].Cues = append(tracks[i].Cues, c)
	}
	return errors.Wrap(rows.Err(), "masterdb: cues")
}
