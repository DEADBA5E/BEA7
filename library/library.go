package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/DEADBA5E/CDB/folder"
	cdb "github.com/DEADBA5E/CDB/v2"
	"github.com/cockroachdb/errors"
	"golang.org/x/sync/semaphore"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/anlz"
	"github.com/DEADBA5E/DEADBEA7/engines/go/phrase"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
)

const (
	Provider          = "deadbea7"
	ProviderRekordbox = "rekordbox"
)

type Options struct {
	Analyze analyze.Options
	Fill    bool
	Force   bool
	Jobs    int
	Memory  int64
	Scopes  []string
}

type Source struct {
	Provider string
	Version  string
}

func ProviderOf(engine analyze.Backend) string {
	switch engine {
	case "", analyze.Go:
		return Provider
	case analyze.Rekordbox:
		return ProviderRekordbox
	}
	return Provider + "-" + string(engine)
}

func NewSource(ctx context.Context, engine analyze.Backend) (Source, error) {
	b, err := analyze.Open(engine)
	if err != nil {
		return Source{}, err
	}
	info, err := b.Info(ctx)
	if err != nil {
		return Source{}, errors.Wrap(err, "library")
	}
	return Source{Provider: ProviderOf(engine), Version: info.Version}, nil
}

type Track struct {
	Path    string
	Seconds int64
	UUID    string
}

const typicalSeconds = 5 * 60

// ! TrackMemory is about the most memory analyzing a track of that length takes, in bytes: decoding and
// ! the full-length buffers grow with it, about 80 MB a minute. Unknown lengths count as five minutes.
func TrackMemory(seconds int64) int64 {
	if seconds <= 0 {
		seconds = typicalSeconds
	}
	return 32<<20 + seconds*(80<<20)/60
}

type Outcome struct {
	Err   error
	Of    int
	Track Track
}

// ! gone and observed read the rows folder.Sync keeps for a track's files. fresh leaves out an analysis of
// ! what a file was before it changed, but no device import, which may hold the user's own cues.
const (
	fresh = `(a.version IS NULL OR a.analyzed_at>=coalesce(` + observed + `, ''))`
	gone  = `(EXISTS (SELECT 1 FROM catalog_tracks c WHERE c.track_uuid=t.uuid AND c.provider='` + folder.Provider + `')
		AND NOT EXISTS (SELECT 1 FROM catalog_tracks c WHERE c.track_uuid=t.uuid AND c.provider='` + folder.Provider + `' AND c.file_uri IS NOT NULL))`
	observed = `(SELECT max(c.observed_at) FROM catalog_tracks c WHERE c.track_uuid=t.uuid AND c.provider='` + folder.Provider + `' AND c.file_path=t.file_path)`
)

// ! Tracks lists the tracks with a file at or below one of the paths, relative to the content root; no
// ! paths, or an empty one, means all.
func Tracks(ctx context.Context, db cdb.DBTX, scopes []string) ([]Track, error) {
	return list(ctx, db, scopes, "")
}

// ! Pending lists the tracks a provider hasn't analyzed since their file last changed. An analysis
// ! without a beat grid was made without the model weights and doesn't count.
func Pending(ctx context.Context, db cdb.DBTX, provider string, scopes []string) ([]Track, error) {
	return list(ctx, db, scopes, ` AND NOT EXISTS (SELECT 1 FROM analyses a WHERE a.track_uuid=t.uuid AND a.provider=? AND a.version IS NOT NULL AND a.analyzed_at>=coalesce(`+observed+`, '')
		AND EXISTS (SELECT 1 FROM beats b WHERE b.analysis_uuid=a.uuid))`, provider)
}

// ! Missing lists the tracks that lack an analysis, by anyone, of the file as it is now with all the
// ! waveforms a CDJ shows and, when beats is set, a beat grid.
func Missing(ctx context.Context, db cdb.DBTX, beats bool, scopes []string) ([]Track, error) {
	return list(ctx, db, scopes, ` AND NOT EXISTS (SELECT 1 FROM analyses a WHERE a.track_uuid=t.uuid AND `+fresh+`
		AND (SELECT count(DISTINCT w.kind) FROM waveforms w WHERE w.analysis_uuid=a.uuid AND w.kind IN (`+waveKinds+`))=?
		AND (NOT ? OR EXISTS (SELECT 1 FROM beats b WHERE b.analysis_uuid=a.uuid)))`, len(waves), beats)
}

func list(ctx context.Context, db cdb.DBTX, scopes []string, where string, args ...any) ([]Track, error) {
	rows, err := db.QueryContext(ctx, "SELECT uuid, file_path, coalesce(duration, 0) FROM tracks t WHERE file_path IS NOT NULL AND NOT "+gone+where+" ORDER BY file_path", args...)
	if err != nil {
		return nil, errors.Wrap(err, "library")
	}
	defer rows.Close()
	var out []Track
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.UUID, &t.Path, &t.Seconds); err != nil {
			return nil, errors.Wrap(err, "library")
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(err, "library")
	}
	in, err := within(ctx, db, scopes)
	if err != nil || in == nil {
		return out, err
	}
	return slices.DeleteFunc(out, func(t Track) bool { return !in[t.UUID] }), nil
}

func within(ctx context.Context, db cdb.DBTX, scopes []string) (map[string]bool, error) {
	if len(scopes) == 0 || slices.Contains(scopes, "") {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT uuid, file_path FROM tracks WHERE file_path IS NOT NULL
		UNION SELECT track_uuid, file_path FROM catalog_tracks WHERE provider=? AND file_uri IS NOT NULL`, folder.Provider)
	if err != nil {
		return nil, errors.Wrap(err, "library")
	}
	defer rows.Close()
	in := map[string]bool{}
	for rows.Next() {
		var uuid, path string
		if err := rows.Scan(&uuid, &path); err != nil {
			return nil, errors.Wrap(err, "library")
		}
		if slices.ContainsFunc(scopes, func(s string) bool { return path == s || strings.HasPrefix(path, s+"/") }) {
			in[uuid] = true
		}
	}
	return in, errors.Wrap(rows.Err(), "library")
}

func Analyze(ctx context.Context, db *sql.DB, root string, o Options, report func(Outcome)) error {
	if err := cdb.CheckWritable(ctx, db); err != nil {
		return errors.Wrap(err, "library")
	}
	src, err := NewSource(ctx, o.Analyze.Backend)
	if err != nil {
		return err
	}
	if o.Analyze.NoBeats {
		src.Version = pipeline.ModuleVersion() + " without beats"
	}
	var tracks []Track
	switch {
	case o.Fill:
		tracks, err = Missing(ctx, db, !o.Analyze.NoBeats, o.Scopes)
	case o.Force:
		tracks, err = Tracks(ctx, db, o.Scopes)
	default:
		tracks, err = Pending(ctx, db, src.Provider, o.Scopes)
	}
	if err != nil {
		return err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	queue := make(chan Track)
	budget := newBudget(o.Memory)
	for range max(o.Jobs, 1) {
		wg.Go(func() {
			for t := range queue {
				err := budget.run(ctx, TrackMemory(t.Seconds), func() error {
					return analyzeTrackSafely(ctx, db, &mu, root, t, src, o)
				})
				if ctx.Err() != nil && err != nil {
					continue
				}
				mu.Lock()
				report(Outcome{Err: err, Of: len(tracks), Track: t})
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

var analyzeFile = analyze.File

// ! budget lets tracks run together only while their memory fits, so that a few long mixes don't run
// ! at once; a track that needs more than all of it runs alone.
type budget struct {
	limit int64
	sem   *semaphore.Weighted
}

func newBudget(limit int64) budget {
	if limit <= 0 {
		return budget{}
	}
	return budget{limit, semaphore.NewWeighted(limit)}
}

func (b budget) run(ctx context.Context, need int64, f func() error) error {
	if b.sem == nil {
		return f()
	}
	need = min(need, b.limit)
	if err := b.sem.Acquire(ctx, need); err != nil {
		return err
	}
	defer b.sem.Release(need)
	return f()
}

// ! ErrCrash marks a track whose analysis panicked; the run goes on with the other tracks.
var ErrCrash = pipeline.ErrCrash

func analyzeTrackSafely(ctx context.Context, db *sql.DB, mu *sync.Mutex, root string, t Track, src Source, o Options) (err error) {
	file := filepath.Join(root, filepath.FromSlash(t.Path))
	defer func() {
		if r := recover(); r != nil {
			err = errors.Mark(errors.Newf("library: crash analyzing %s: %v", file, r), ErrCrash)
		}
	}()
	err = analyzeTrack(ctx, db, mu, root, t, src, o)
	if errors.Is(err, ErrCrash) {
		return errors.Wrapf(err, "library: crash analyzing %s", file)
	}
	return err
}

func analyzeTrack(ctx context.Context, db *sql.DB, mu *sync.Mutex, root string, t Track, src Source, o Options) error {
	rel := filepath.FromSlash(t.Path)
	if !filepath.IsLocal(rel) {
		return errors.Newf("library: path %q leaves the content root", t.Path)
	}
	started := cdb.Now()
	r, err := analyzeFile(ctx, filepath.Join(root, rel), o.Analyze)
	if err != nil {
		return err
	}
	r.Path = t.Path
	lib, err := ToCDB(t.UUID, r, src)
	if err != nil {
		return err
	}
	lib.Analyses[0].AnalyzedAt = &started
	mu.Lock()
	defer mu.Unlock()
	if o.Fill {
		return fill(ctx, db, lib, tagMap(r.Tags), src)
	}
	return save(ctx, db, lib, src)
}

// ! Save replaces the provider's earlier analysis of the track. The new one becomes the track's current
// ! analysis when there is none, when it replaces the current one, or when the current one is out of date.
func Save(ctx context.Context, db *sql.DB, trackUUID string, r *analyze.Result, src Source) error {
	lib, err := ToCDB(trackUUID, r, src)
	if err != nil {
		return err
	}
	return save(ctx, db, lib, src)
}

func save(ctx context.Context, db *sql.DB, lib cdb.Library, src Source) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "library")
	}
	defer tx.Rollback()
	a := lib.Analyses[0]
	if err := remove(ctx, tx, a.TrackUuid, src.Provider); err != nil {
		return err
	}
	if err := cdb.SaveTx(ctx, tx, lib); err != nil {
		return err
	}
	var current bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM analyses a JOIN tracks t ON t.uuid=a.track_uuid WHERE t.uuid=? AND a.selected=1 AND `+fresh+`)`, a.TrackUuid).Scan(&current); err != nil {
		return errors.Wrap(err, "library")
	}
	if !current {
		if err := use(ctx, tx, a.TrackUuid, a.Uuid); err != nil {
			return err
		}
	}
	return errors.Wrap(tx.Commit(), "library")
}

// ! fill adds to the provider's analysis of the file as it is now only the values, rows and ANLZ tags
// ! it lacks, or saves a new one when there is none. It never replaces or deselects an analysis of the
// ! file as it is now: the one it fills or adds becomes the track's current analysis only when the
// ! track has none of it, and gives the track a tempo and key only where it has none, or has those of the
// ! current analysis of what the file was before it changed. The provider's own analyses of that file are
// ! dropped, as save drops them. Completing an analysis made without beats takes the version of the run
// ! that found them.
func fill(ctx context.Context, db *sql.DB, lib cdb.Library, tags map[string][]byte, src Source) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "library")
	}
	defer tx.Rollback()
	a := lib.Analyses[0]
	var target string
	err = tx.QueryRowContext(ctx, `SELECT a.uuid FROM analyses a JOIN tracks t ON t.uuid=a.track_uuid WHERE t.uuid=? AND a.provider=? AND a.version IS NOT NULL AND `+fresh+`
		ORDER BY a.analyzed_at DESC, a.uuid DESC LIMIT 1`, a.TrackUuid, src.Provider).Scan(&target)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		target = a.Uuid
		err = cdb.SaveTx(ctx, tx, lib)
	case err == nil:
		err = complete(ctx, tx, target, lib, tags, src)
	}
	if err != nil {
		return errors.Wrap(err, "library")
	}
	const stale = `(SELECT %s FROM analyses a JOIN tracks t ON t.uuid=a.track_uuid WHERE t.uuid=?1 AND a.selected=1 AND NOT ` + fresh + `)`
	if _, err := tx.ExecContext(ctx, "UPDATE tracks SET bpm_100=nullif(bpm_100, "+fmt.Sprintf(stale, "a.bpm_100")+`), "key"=nullif("key", `+fmt.Sprintf(stale, `a."key"`)+") WHERE uuid=?1", a.TrackUuid); err != nil {
		return errors.Wrap(err, "library")
	}
	if err := removeStale(ctx, tx, a.TrackUuid, src.Provider); err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE analyses SET selected=0 WHERE track_uuid=?1 AND selected=1 AND uuid IN (SELECT a.uuid FROM analyses a JOIN tracks t ON t.uuid=a.track_uuid WHERE t.uuid=?1 AND NOT ` + fresh + `)`,
		`UPDATE analyses SET selected=1 WHERE uuid=?2 AND NOT EXISTS (SELECT 1 FROM analyses WHERE track_uuid=?1 AND selected=1)`,
		`UPDATE tracks SET bpm_100=coalesce(tracks.bpm_100, a.bpm_100), "key"=coalesce(tracks."key", a."key") FROM analyses a WHERE tracks.uuid=?1 AND a.uuid=?2 AND a.selected=1`,
	} {
		if _, err := tx.ExecContext(ctx, q, a.TrackUuid, target); err != nil {
			return errors.Wrap(err, "library")
		}
	}
	return errors.Wrap(tx.Commit(), "library")
}

func complete(ctx context.Context, tx *sql.Tx, target string, lib cdb.Library, tags map[string][]byte, src Source) error {
	a := lib.Analyses[0]
	if _, err := tx.ExecContext(ctx, `UPDATE analyses SET bpm_100=coalesce(bpm_100, ?), "key"=coalesce("key", ?), gain=coalesce(gain, ?), lufs=coalesce(lufs, ?),
		peak=coalesce(peak, ?), phrase_end_beat=coalesce(phrase_end_beat, ?) WHERE uuid=?`, a.Bpm100, a.Key, a.Gain, a.Lufs, a.Peak, a.PhraseEndBeat, target); err != nil {
		return err
	}
	has := func(table string) (bool, error) {
		var ok bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+table+" WHERE analysis_uuid=?)", target).Scan(&ok)
		return ok, err
	}
	var add cdb.Library
	beats, err := has("beats")
	if err != nil {
		return err
	}
	if !beats && len(lib.BeatGrids) > 0 {
		add.BeatGrids = []cdb.BeatGrid{{AnalysisUuid: target, BeatsJson: lib.BeatGrids[0].BeatsJson}}
		if _, err := tx.ExecContext(ctx, "UPDATE analyses SET version=? WHERE uuid=?", src.Version, target); err != nil {
			return err
		}
	}
	cues, err := has("cues")
	if err != nil {
		return err
	}
	for _, c := range lib.Cues {
		if !cues {
			c.AnalysisUuid = target
			add.Cues = append(add.Cues, c)
		}
	}
	phrases, err := has("phrases")
	if err != nil {
		return err
	}
	for _, p := range lib.Phrases {
		if !phrases {
			p.AnalysisUuid = target
			add.Phrases = append(add.Phrases, p)
		}
	}
	files, err := analysisFiles(ctx, tx, target)
	if err != nil {
		return err
	}
	if len(files) > 0 || len(lib.AnalysisFiles) > 0 {
		if err := completeFiles(ctx, tx, target, a.TrackUuid, files, tags, &add); err != nil {
			return err
		}
	}
	have, err := kinds(ctx, tx, "waveforms", target)
	if err != nil {
		return err
	}
	var next int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(waveform_id)+1, 0) FROM waveforms WHERE analysis_uuid=?", target).Scan(&next); err != nil {
		return err
	}
	for _, w := range lib.Waveforms {
		if !have[*w.Kind] {
			w.AnalysisUuid, w.WaveformID = target, next
			add.Waveforms = append(add.Waveforms, w)
			next++
		}
	}
	return cdb.SaveTx(ctx, tx, add)
}

// ! completeFiles adds the tags an analysis's ANLZ files lack, and the files it lacks. A run without beats
// ! has no beat grid for a new file, so that one takes it from the files there are.
func completeFiles(ctx context.Context, tx *sql.Tx, target, track string, files, tags map[string][]byte, add *cdb.Library) error {
	all := maps.Clone(tags)
	for _, kind := range slices.Sorted(maps.Keys(files)) {
		f, err := anlz.Parse(files[kind])
		if err != nil {
			return errors.Wrap(err, "library")
		}
		maps.Copy(all, f.Tags)
	}
	made := anlz.Files(all)
	for _, kind := range slices.Sorted(maps.Keys(made)) {
		old, ok := files[kind]
		if !ok {
			add.AnalysisFiles = append(add.AnalysisFiles, analysisFile(target, track, kind, made[kind]))
			continue
		}
		data, err := extend(kind, old, made[kind])
		if err != nil {
			return err
		}
		if data == nil {
			continue
		}
		f := analysisFile(target, track, kind, data)
		if _, err := tx.ExecContext(ctx, "UPDATE analysis_files SET data=?, sha256=? WHERE analysis_uuid=? AND kind=?", f.Data, f.Sha256, target, kind); err != nil {
			return err
		}
	}
	return nil
}

func analysisFile(analysis, track, kind string, data []byte) cdb.AnalysisFile {
	sum := sha256.Sum256(data)
	return cdb.AnalysisFile{AnalysisUuid: analysis, Data: data, Kind: kind, Path: new(anlz.DevicePath(track, kind)), Sha256: new(hex.EncodeToString(sum[:]))}
}

func analysisFiles(ctx context.Context, tx *sql.Tx, analysis string) (map[string][]byte, error) {
	rows, err := tx.QueryContext(ctx, "SELECT kind, data FROM analysis_files WHERE analysis_uuid=?", analysis)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var kind string
		var data []byte
		if err := rows.Scan(&kind, &data); err != nil {
			return nil, err
		}
		out[kind] = data
	}
	return out, rows.Err()
}

// ! extend adds to an ANLZ file the tags it lacks from another of the same kind, keeping the ones it has;
// ! it is nil when there are none to add.
func extend(kind string, old, add []byte) ([]byte, error) {
	have, err := anlz.Parse(old)
	if err != nil {
		return nil, errors.Wrap(err, "library")
	}
	more, err := anlz.Parse(add)
	if err != nil {
		return nil, errors.Wrap(err, "library")
	}
	tags := maps.Clone(have.Tags)
	for name, t := range more.Tags {
		if _, ok := tags[name]; !ok {
			tags[name] = t
		}
	}
	if len(tags) == len(have.Tags) {
		return nil, nil
	}
	return anlz.Files(tags)[kind], nil
}

func kinds(ctx context.Context, tx *sql.Tx, table, analysis string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT kind FROM "+table+" WHERE analysis_uuid=? AND kind IS NOT NULL", analysis)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

// ! Use makes a provider's analysis of the file as it is now the current one, which gives the track its tempo and key and is
// ! what players and device exports read. An imported analysis is one a device import saved, not Analyze.
func Use(ctx context.Context, db *sql.DB, provider string, imported bool, scopes []string) (used, without int, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, errors.Wrap(err, "library")
	}
	defer tx.Rollback()
	if err := cdb.CheckWritable(ctx, tx); err != nil {
		return 0, 0, errors.Wrap(err, "library")
	}
	tracks, err := Tracks(ctx, tx, scopes)
	if err != nil {
		return 0, 0, err
	}
	for _, t := range tracks {
		var uuid string
		err := tx.QueryRowContext(ctx, `SELECT a.uuid FROM analyses a JOIN tracks t ON t.uuid=a.track_uuid WHERE t.uuid=? AND (? OR a.provider=?) AND (a.version IS NULL)=? AND `+fresh+`
			ORDER BY a.analyzed_at DESC, a.uuid DESC LIMIT 1`,
			t.UUID, imported, provider, imported).Scan(&uuid)
		if errors.Is(err, sql.ErrNoRows) {
			without++
			continue
		}
		if err != nil {
			return 0, 0, errors.Wrap(err, "library")
		}
		if err := use(ctx, tx, t.UUID, uuid); err != nil {
			return 0, 0, err
		}
		used++
	}
	return used, without, errors.Wrap(tx.Commit(), "library")
}

func use(ctx context.Context, tx *sql.Tx, track, analysis string) error {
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

// ! Analyses without a version were imported from a device, not made here, and may hold the user's own cues.
func remove(ctx context.Context, tx *sql.Tx, track, provider string) error {
	return drop(ctx, tx, "SELECT uuid FROM analyses WHERE track_uuid=?1 AND provider=?2 AND version IS NOT NULL", track, provider)
}

func removeStale(ctx context.Context, tx *sql.Tx, track, provider string) error {
	return drop(ctx, tx, "SELECT a.uuid FROM analyses a JOIN tracks t ON t.uuid=a.track_uuid WHERE t.uuid=?1 AND a.provider=?2 AND NOT "+fresh, track, provider)
}

func drop(ctx context.Context, tx *sql.Tx, analyses string, args ...any) error {
	for _, table := range []string{"analysis_files", "beats", "cues", "phrases", "vbr_info", "waveforms", "analyses"} {
		column := "analysis_uuid"
		if table == "analyses" {
			column = "uuid"
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+column+" IN ("+analyses+")", args...); err != nil {
			return errors.Wrap(err, "library")
		}
	}
	return nil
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
	full := len(r.Beats) > 0 || r.Tags.PQTZ != nil
	if full {
		lib.BeatGrids = []cdb.BeatGrid{{AnalysisUuid: a.Uuid, BeatsJson: grid}}
	}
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
	if !full {
		files = nil
	}
	for _, ext := range slices.Sorted(maps.Keys(files)) {
		lib.AnalysisFiles = append(lib.AnalysisFiles, analysisFile(a.Uuid, trackUUID, ext, files[ext]))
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

var waves = []struct {
	entry int
	name  string
	rate  int64
}{
	{entry: 1, name: "PWAV"}, {entry: 1, name: "PWV2"}, {entry: 1, name: "PWV3", rate: 150}, {entry: 6, name: "PWV4"},
	{entry: 2, name: "PWV5", rate: 150}, {entry: 3, name: "PWV6"}, {entry: 3, name: "PWV7", rate: 150},
}

var waveKinds = func() string {
	names := make([]string, len(waves))
	for i, w := range waves {
		names[i] = "'" + w.name + "'"
	}
	return strings.Join(names, ",")
}()

func waveforms(analysis, provider string, tags map[string][]byte) ([]cdb.Waveform, error) {
	var out []cdb.Waveform
	for _, w := range waves {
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
