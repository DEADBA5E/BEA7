package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"maps"
	"path/filepath"
	"slices"
	"sync"

	cdb "github.com/DEADBA5E/CDB"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/anlz"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
)

const (
	Provider          = "deadbea7"
	ProviderRekordbox = "rekordbox"
)

type Options struct {
	Again   bool
	Analyze analyze.Options
	Jobs    int
	Select  bool
}

type Source struct {
	Provider string
	Version  string
}

func NewSource(ctx context.Context, name analyze.Backend) (Source, error) {
	b, err := analyze.Open(name)
	if err != nil {
		return Source{}, err
	}
	info, err := b.Info(ctx)
	if err != nil {
		return Source{}, errors.Wrap(err, "library")
	}
	s := Source{Provider: Provider + "-" + info.Name, Version: info.Version}
	switch name {
	case "", analyze.Go:
		s.Provider = Provider
	case analyze.Rekordbox:
		s.Provider = ProviderRekordbox
	}
	return s, nil
}

type Track struct {
	Path string
	UUID string
}

type Outcome struct {
	Err   error
	Track Track
}

// ! Reselects a provider's newest saved analysis where another is current, so changing Options.Select
// ! needs no new analysis.
func Promote(ctx context.Context, db *sql.DB, provider string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "library")
	}
	defer tx.Rollback()
	const newest = `(SELECT a.uuid FROM analyses a WHERE a.track_uuid=t.uuid AND a.provider=?1 AND a.version IS NOT NULL ORDER BY a.analyzed_at DESC, a.uuid DESC LIMIT 1)`
	const stale = `SELECT t.uuid, ` + newest + ` AS want FROM tracks t WHERE EXISTS (SELECT 1 FROM analyses a WHERE a.track_uuid=t.uuid AND a.provider=?1 AND a.version IS NOT NULL)
		AND NOT EXISTS (SELECT 1 FROM analyses a WHERE a.track_uuid=t.uuid AND a.provider=?1 AND a.version IS NOT NULL AND a.selected=1)`
	rows, err := tx.QueryContext(ctx, stale, provider)
	if err != nil {
		return errors.Wrap(err, "library")
	}
	defer rows.Close()
	type choice struct{ analysis, track string }
	var choices []choice
	for rows.Next() {
		var c choice
		if err := rows.Scan(&c.track, &c.analysis); err != nil {
			return errors.Wrap(err, "library")
		}
		choices = append(choices, c)
	}
	if err := errors.CombineErrors(rows.Err(), rows.Close()); err != nil {
		return errors.Wrap(err, "library")
	}
	for _, c := range choices {
		if err := selectAnalysis(ctx, tx, c.track, c.analysis); err != nil {
			return err
		}
	}
	return errors.Wrap(tx.Commit(), "library")
}

func selectAnalysis(ctx context.Context, tx *sql.Tx, track, analysis string) error {
	for _, q := range []string{
		`UPDATE analyses SET selected=0 WHERE track_uuid=?1 AND uuid<>?2`,
		`UPDATE analyses SET selected=1 WHERE track_uuid=?1 AND uuid=?2`,
		`UPDATE tracks SET bpm_100=coalesce(a.bpm_100, tracks.bpm_100), "key"=coalesce(a."key", tracks."key") FROM analyses a WHERE tracks.uuid=?1 AND a.uuid=?2`,
	} {
		if _, err := tx.ExecContext(ctx, q, track, analysis); err != nil {
			return errors.Wrap(err, "library")
		}
	}
	return nil
}

func Pending(ctx context.Context, db cdb.DBTX, provider string) ([]Track, error) {
	rows, err := db.QueryContext(ctx, `SELECT uuid, file_path FROM tracks t WHERE file_path IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM analyses a WHERE a.track_uuid=t.uuid AND a.provider=? AND a.version IS NOT NULL) ORDER BY file_path`, provider)
	if err != nil {
		return nil, errors.Wrap(err, "library")
	}
	defer rows.Close()
	var out []Track
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.UUID, &t.Path); err != nil {
			return nil, errors.Wrap(err, "library")
		}
		out = append(out, t)
	}
	return out, errors.Wrap(rows.Err(), "library")
}

func Analyze(ctx context.Context, db *sql.DB, root string, o Options, report func(Outcome)) error {
	src, err := NewSource(ctx, o.Analyze.Backend)
	if err != nil {
		return err
	}
	if o.Select && !o.Again {
		if err := Promote(ctx, db, src.Provider); err != nil {
			return err
		}
	}
	done := src.Provider
	if o.Again {
		done = ""
	}
	tracks, err := Pending(ctx, db, done)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	queue := make(chan Track)
	for range max(o.Jobs, 1) {
		wg.Go(func() {
			for t := range queue {
				err := analyzeTrack(ctx, db, &mu, root, t, src, o)
				if ctx.Err() != nil && err != nil {
					continue
				}
				mu.Lock()
				report(Outcome{Err: err, Track: t})
				mu.Unlock()
			}
		})
	}
feed:
	for _, t := range tracks {
		select {
		case queue <- t:
		case <-ctx.Done():
			break feed
		}
	}
	close(queue)
	wg.Wait()
	return ctx.Err()
}

func analyzeTrack(ctx context.Context, db *sql.DB, mu *sync.Mutex, root string, t Track, src Source, o Options) error {
	rel := filepath.FromSlash(t.Path)
	if !filepath.IsLocal(rel) {
		return errors.Newf("library: path %q leaves the content root", t.Path)
	}
	r, err := analyze.File(ctx, filepath.Join(root, rel), o.Analyze)
	if err != nil {
		return err
	}
	r.Path = t.Path
	mu.Lock()
	defer mu.Unlock()
	return Save(ctx, db, t.UUID, r, src, o)
}

// ! A selected analysis becomes the track's current one and gives it its tempo and key, which device
// ! exports read; otherwise it is kept alongside for comparison. Options.Again replaces the provider's
// ! earlier analyses of the track, and the new one is selected if one of those was.
func Save(ctx context.Context, db *sql.DB, trackUUID string, r *analyze.Result, src Source, o Options) error {
	lib, err := ToCDB(trackUUID, r, src)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "library")
	}
	defer tx.Rollback()
	selected := o.Select
	if o.Again {
		replaced, err := remove(ctx, tx, trackUUID, src.Provider)
		if err != nil {
			return err
		}
		selected = selected || replaced
	}
	if err := cdb.SaveTx(ctx, tx, lib); err != nil {
		return err
	}
	if selected {
		if err := selectAnalysis(ctx, tx, trackUUID, lib.Analyses[0].Uuid); err != nil {
			return err
		}
	}
	return errors.Wrap(tx.Commit(), "library")
}

// ! Analyses without a version were imported from a device, not made here, and may hold the user's own cues.
func remove(ctx context.Context, tx *sql.Tx, track, provider string) (selected bool, err error) {
	const analyses = "SELECT uuid FROM analyses WHERE track_uuid=? AND provider=? AND version IS NOT NULL"
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS ("+analyses+" AND selected=1)", track, provider).Scan(&selected); err != nil {
		return false, errors.Wrap(err, "library")
	}
	for _, table := range []string{"analysis_files", "beats", "cues", "phrases", "vbr_info", "waveforms"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE analysis_uuid IN ("+analyses+")", track, provider); err != nil {
			return false, errors.Wrap(err, "library")
		}
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM analyses WHERE track_uuid=? AND provider=? AND version IS NOT NULL", track, provider)
	return selected, errors.Wrap(err, "library")
}

func ToCDB(trackUUID string, r *analyze.Result, src Source) (cdb.Library, error) {
	a := cdb.Analysis{
		AnalyzedAt: new(cdb.Now()), AudioPath: &r.Path, Provider: &src.Provider, TrackUuid: trackUUID, Uuid: cdb.NewUUID(), Version: &src.Version,
	}
	if r.BPM > 0 {
		a.Bpm100 = new(int64(r.BPM))
	}
	if r.Key != nil {
		k, ok := cdb.KeyFromRekordboxCode(r.Key.Code)
		if !ok {
			return cdb.Library{}, errors.Newf("library: key code %d", r.Key.Code)
		}
		a.Key = &k
	}
	if l := r.Loudness; l != nil {
		a.Gain, a.Lufs, a.Peak = new(float64(l.Gain)), &l.LUFS, &l.SamplePeak
	}
	var lib cdb.Library
	beats := make([]cdb.Beat, len(r.Beats))
	for i, b := range r.Beats {
		beats[i] = cdb.Beat{int64(b.Num), int64(b.BPM), int64(b.Ms), b.Us}
	}
	grid, err := cdb.EncodeBeats(beats)
	if err != nil {
		return cdb.Library{}, errors.Wrap(err, "library")
	}
	lib.BeatGrids = []cdb.BeatGrid{{AnalysisUuid: a.Uuid, BeatsJson: grid}}
	for i, c := range r.Cues {
		lib.Cues = append(lib.Cues, cdb.Cue{AnalysisUuid: a.Uuid, CueIndex: int64(i), HotCue: new(int64(c.Kind)), Kind: new("hot_cue"), Source: &src.Provider, TimeMs: new(int64(c.InMsec))})
	}
	tags := tagMap(r.Tags)
	if pssi := tags["PSSI"]; len(pssi) > 0 {
		p, err := phrase.ParsePSSI(pssi)
		if err != nil {
			return cdb.Library{}, errors.Wrap(err, "library")
		}
		a.PhraseEndBeat = new(int64(p.EndBeat))
		lib.Phrases = phrases(a.Uuid, p)
	}
	if lib.Waveforms, err = waveforms(a.Uuid, src.Provider, tags); err != nil {
		return cdb.Library{}, err
	}
	files := anlz.Files(tags)
	for _, ext := range slices.Sorted(maps.Keys(files)) {
		sum := sha256.Sum256(files[ext])
		lib.AnalysisFiles = append(lib.AnalysisFiles, cdb.AnalysisFile{
			AnalysisUuid: a.Uuid, Data: files[ext], Kind: ext, Path: new(anlz.DevicePath(trackUUID, ext)), Sha256: new(hex.EncodeToString(sum[:])),
		})
	}
	lib.Analyses = []cdb.Analysis{a}
	return lib, nil
}

func phrases(analysis string, r *phrase.Result) []cdb.Phrase {
	moods := map[int]string{1: "high", 2: "mid", 3: "low"}
	out := make([]cdb.Phrase, len(r.Phrases))
	for i, p := range r.Phrases {
		out[i] = cdb.Phrase{
			AnalysisUuid: analysis, BeatGrid: new(int64(p.Beat)), Index: new(int64(i + 1)), KindCode: new(int64(p.Kind)), MoodCode: new(int64(r.Mood)),
			PhraseIndex: int64(i), Variant1: new(int64(p.Beat4)), Variant2: new(int64(p.Moriage)), Variant3: new(int64(p.Aori)),
		}
		if m, ok := moods[r.Mood]; ok {
			out[i].Mood = &m
		}
		if k := kindName(r.Mood, p.Kind); k != "" {
			out[i].Kind = &k
		}
	}
	return out
}

func kindName(mood, kind int) string {
	names := map[int][]string{
		1: {"intro", "up", "down", "", "chorus", "outro"},
		2: {"intro", "verse 1", "verse 2", "verse 3", "verse 4", "verse 5", "verse 6", "bridge", "chorus", "outro"},
		3: {"intro", "verse 1", "verse 1", "verse 1", "verse 2", "verse 2", "verse 2", "bridge", "chorus", "outro"},
	}[mood]
	if kind < 1 || kind > len(names) {
		return ""
	}
	return names[kind-1]
}

func waveforms(analysis, provider string, tags map[string][]byte) ([]cdb.Waveform, error) {
	var out []cdb.Waveform
	for _, w := range []struct {
		entry int
		name  string
		rate  int64
	}{
		{entry: 1, name: "PWAV"}, {entry: 1, name: "PWV2"}, {entry: 1, name: "PWV3", rate: 150}, {entry: 6, name: "PWV4"},
		{entry: 2, name: "PWV5", rate: 150}, {entry: 3, name: "PWV6"}, {entry: 3, name: "PWV7", rate: 150},
	} {
		t := tags[w.name]
		if len(t) == 0 {
			continue
		}
		if len(t) < 12 {
			return nil, errors.Newf("library: %s tag of %d bytes", w.name, len(t))
		}
		header := int(binary.BigEndian.Uint32(t[4:]))
		if header < 12 || header > len(t) || (len(t)-header)%w.entry != 0 {
			return nil, errors.Newf("library: %s header of %d in %d bytes", w.name, header, len(t))
		}
		data := t[header:]
		row := cdb.Waveform{
			AnalysisUuid: analysis, Data: data, EntryBytes: new(int64(w.entry)), EntryCount: new(int64(len(data) / w.entry)), Kind: new(w.name), Source: &provider, WaveformID: int64(len(out)),
		}
		if w.rate > 0 {
			row.Rate = &w.rate
		}
		out = append(out, row)
	}
	return out, nil
}

func tagMap(t analyze.Tags) map[string][]byte {
	return map[string][]byte{
		"PQT2": t.PQT2, "PQTZ": t.PQTZ, "PSSI": t.PSSI, "PWAV": t.PWAV, "PWV2": t.PWV2, "PWV3": t.PWV3,
		"PWV4": t.PWV4, "PWV5": t.PWV5, "PWV6": t.PWV6, "PWV7": t.PWV7, "PWVC": t.PWVC,
	}
}
