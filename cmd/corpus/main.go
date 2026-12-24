package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DEADBA5E/DEADBEA7/anlz"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/engines/go/key"
	"github.com/DEADBA5E/DEADBEA7/engines/go/pipeline"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
	"github.com/DEADBA5E/DEADBEA7/internal/masterdb"
)

type score struct {
	bpm    int32
	cues   string
	grid   string
	key    string
	phrase string
}

func main() {
	home, _ := os.UserHomeDir()
	db := flag.String("db", filepath.Join(home, masterdb.DefaultPath), "rekordbox's master.db")
	n := flag.Int("n", 0, "random sample size (0 = all)")
	seed := flag.Uint64("seed", 7, "sample seed")
	share := flag.String("share", "", "rekordbox share directory holding the ANLZ files (default: share next to -db)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, *db, *share, *n, *seed)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "corpus:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dbPath, share string, n int, seed uint64) error {
	if share == "" {
		share = filepath.Join(filepath.Dir(dbPath), "share")
	}
	lib, err := masterdb.Open(dbPath)
	if err != nil {
		return err
	}
	all, err := lib.Tracks()
	if cerr := lib.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	var tracks []masterdb.Track
	for _, t := range all {
		if _, err := os.Stat(t.Path); err == nil && t.AnalysisPath != "" {
			tracks = append(tracks, t)
		}
	}
	fmt.Fprintf(os.Stderr, "corpus: %d of %d tracks in %s have audio and an analysis\n", len(tracks), len(all), dbPath)
	if n > 0 && n < len(tracks) {
		rand.New(rand.NewPCG(seed, 0)).Shuffle(len(tracks), func(i, j int) { tracks[i], tracks[j] = tracks[j], tracks[i] })
		tracks = tracks[:n]
	}
	e, err := pipeline.Default()
	if err != nil {
		return err
	}
	counts := map[string]int{}
	fmt.Println("id\tgrid\tkey\tphrase\tcues\tbpm\tdb_bpm\tsecs\tpath")
	for _, t := range tracks {
		t0 := time.Now()
		s := scoreTrack(ctx, e, filepath.Join(share, filepath.FromSlash(strings.TrimPrefix(t.AnalysisPath, "/"))), t)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		for k, v := range map[string]string{"cues": s.cues, "grid": s.grid, "key": s.key, "phrase": s.phrase} {
			counts[k+" "+v]++
		}
		fmt.Printf("%s\t%s\t%s\t%s\t%s\t%.2f\t%.2f\t%.1f\t%s\n", t.ID, s.grid, s.key, s.phrase, s.cues, float64(s.bpm)/100,
			float64(t.BPM)/100, time.Since(t0).Seconds(), t.Path)
	}
	fmt.Fprintf(os.Stderr, "corpus: %d tracks: %v\n", len(tracks), counts)
	return nil
}

// ! The collection may hold grids from older analyses under other BPM range settings, so a grid
// ! that matches only under another range is reported as EXACT_RANGE<n>; the key, phrase and cues
// ! are only scored when the grid is exact under the default range, since they depend on it.
func scoreTrack(ctx context.Context, e *pipeline.Engine, dat string, t masterdb.Track) score {
	s := score{cues: "-", key: "-", phrase: "-"}
	f, err := anlz.Read(dat)
	if err != nil {
		s.grid = "NO_ANLZ"
		return s
	}
	pqtz, err := f.Tag("PQTZ")
	if err != nil {
		s.grid = "NO_ANLZ"
		return s
	}
	r, err := e.File(ctx, t.Path, pipeline.Options{})
	if err != nil {
		s.grid = "ERROR"
		fmt.Fprintf(os.Stderr, "corpus: %s: %v\n", t.Path, err)
		return s
	}
	s.grid, s.bpm = "DIFF", r.BPM
	if bytes.Equal(grid.PQTZTag(r.Beats), pqtz) && r.BPM == t.BPM {
		s.grid = "EXACT"
	} else {
		for rng := 2; rng < len(grid.BPMRangeList); rng++ {
			if beats, b := r.Stages.Grid(rng); bytes.Equal(grid.PQTZTag(beats), pqtz) && b == t.BPM {
				s.grid, s.bpm = fmt.Sprintf("EXACT_RANGE%d", rng), b
				break
			}
		}
	}
	if s.grid != "EXACT" {
		return s
	}
	s.key = match(r.Key != nil && key.Name(r.Key.Key) == t.Key)
	if ext, err := anlz.Read(strings.TrimSuffix(dat, ".DAT") + ".EXT"); err == nil {
		want, _ := ext.Tag("PSSI")
		switch {
		case want == nil && r.Phrase == nil:
			s.phrase = "NONE"
		case want != nil && r.Phrase != nil:
			s.phrase = match(bytes.Equal(golden.MaskPSSI(r.Phrase.PSSI()), golden.MaskPSSI(want)))
		default:
			s.phrase = "DIFF"
		}
	}
	var got []masterdb.Cue
	if r.Cue != nil {
		for _, c := range r.Cue.Rows {
			got = append(got, masterdb.Cue{InFrame: c.InFrame, InMpegAbs: c.InMpegAbs, InMpegFrame: c.InMpegFrame, InMsec: c.InMsec})
		}
	}
	want := make([]masterdb.Cue, len(t.Cues))
	for i, c := range t.Cues {
		c.Kind = 0
		want[i] = c
	}
	switch {
	case len(want) == 0 && len(got) == 0:
		s.cues = "NONE"
	case len(want) == 0:
		s.cues = "NO_DB_CUES"
	default:
		s.cues = match(slices.Equal(got, want))
	}
	return s
}

func match(ok bool) string {
	if ok {
		return "EXACT"
	}
	return "DIFF"
}
