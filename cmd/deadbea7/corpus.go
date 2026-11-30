package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/DEADBA5E/DEADBEA7/internal/anlz"
	"github.com/DEADBA5E/DEADBEA7/internal/beat/grid"
	"github.com/DEADBA5E/DEADBEA7/internal/golden"
	"github.com/DEADBA5E/DEADBEA7/internal/pipeline"
)

type corpusTrack struct {
	audio string
	dat   string
	ext   *anlz.File
	pqtz  []byte
}

func corpusCmd(ctx context.Context, args []string) error {
	home, _ := os.UserHomeDir()
	fl := flag.NewFlagSet("corpus", flag.ContinueOnError)
	n := fl.Int("n", 0, "random sample size (0 = all)")
	seed := fl.Uint64("seed", 7, "sample seed")
	share := fl.String("share", filepath.Join(home, "Library/Pioneer/rekordbox/share"), "rekordbox share directory (holds PIONEER/USBANLZ)")
	music := fl.String("music", filepath.Join(home, "Music"), "folder holding the collection's audio files")
	if err := fl.Parse(args); err != nil {
		return err
	}
	tracks, skipped, err := corpusTracks(filepath.Join(*share, "PIONEER", "USBANLZ"), *music)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "deadbea7: %d analyses matched to audio in %s, %d skipped (audio not found or file name not unique)\n", len(tracks), *music, skipped)
	if *n > 0 && *n < len(tracks) {
		rand.New(rand.NewPCG(*seed, 0)).Shuffle(len(tracks), func(i, j int) { tracks[i], tracks[j] = tracks[j], tracks[i] })
		tracks = tracks[:*n]
	}
	e, err := pipeline.Default()
	if err != nil {
		return err
	}
	counts := map[string]int{}
	fmt.Println("anlz\tgrid\tphrase\tbpm\tsecs\tpath")
	for _, t := range tracks {
		t0 := time.Now()
		gridStatus, phraseStatus, bpm := scoreTrack(ctx, e, t)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		counts["grid "+gridStatus]++
		counts["phrase "+phraseStatus]++
		rel, _ := filepath.Rel(*share, filepath.Dir(t.dat))
		fmt.Printf("%s\t%s\t%s\t%.2f\t%.1f\t%s\n", rel, gridStatus, phraseStatus, float64(bpm)/100, time.Since(t0).Seconds(), t.audio)
	}
	fmt.Fprintf(os.Stderr, "deadbea7: %d tracks: %v\n", len(tracks), counts)
	return nil
}

// ! Local ANLZ files record only "?/<file name>" in PPTH (the full path is in rekordbox's encrypted
// ! database), so an analysis is matched to the one audio file of that name under the music folder.
func corpusTracks(root, music string) (tracks []corpusTrack, skipped int, err error) {
	audio := map[string][]string{}
	if err := filepath.WalkDir(music, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			audio[d.Name()] = append(audio[d.Name()], p)
		}
		return nil
	}); err != nil {
		return nil, 0, err
	}
	byName := map[string][]corpusTrack{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() != "ANLZ0000.DAT" {
			return err
		}
		f, err := anlz.Read(p)
		if err != nil {
			skipped++
			return nil
		}
		name, err := f.Path()
		if err != nil {
			skipped++
			return nil
		}
		t := corpusTrack{dat: p}
		t.pqtz, _ = f.Tag("PQTZ")
		t.ext, _ = anlz.Read(filepath.Join(filepath.Dir(p), "ANLZ0000.EXT"))
		name = filepath.Base(name)
		byName[name] = append(byName[name], t)
		return nil
	})
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		ts := byName[name]
		if len(ts) != 1 || len(audio[name]) != 1 {
			skipped += len(ts)
			continue
		}
		ts[0].audio = audio[name][0]
		tracks = append(tracks, ts[0])
	}
	return tracks, skipped, err
}

// ! The share directory may hold grids from older analyses under other BPM range settings, so a
// ! grid that matches only under another range is reported as EXACT_RANGE<n>.
func scoreTrack(ctx context.Context, e *pipeline.Engine, t corpusTrack) (gridStatus, phraseStatus string, bpm int32) {
	if t.pqtz == nil {
		return "NO_ANLZ", "NO_ANLZ", 0
	}
	r, err := e.File(ctx, t.audio, pipeline.Options{NoCue: true, NoKey: true})
	if err != nil {
		return "ERROR", "ERROR", 0
	}
	gridStatus, bpm = "DIFF", r.BPM
	if bytes.Equal(grid.PQTZTag(r.Beats), t.pqtz) {
		gridStatus = "EXACT"
	} else {
		for rng := 2; rng < len(grid.BPMRangeList); rng++ {
			if beats, b := r.Stages.Grid(rng); bytes.Equal(grid.PQTZTag(beats), t.pqtz) {
				gridStatus, bpm = fmt.Sprintf("EXACT_RANGE%d", rng), b
				rr, err := e.File(ctx, t.audio, pipeline.Options{BPMRange: rng, NoCue: true, NoKey: true})
				if err != nil {
					return gridStatus, "ERROR", bpm
				}
				r = rr
				break
			}
		}
	}
	var want []byte
	if t.ext != nil {
		want, _ = t.ext.Tag("PSSI")
	}
	switch {
	case want == nil && r.Phrase == nil:
		phraseStatus = "NONE"
	case want == nil:
		phraseStatus = "NO_ANLZ"
	case r.Phrase != nil && slices.Equal(golden.MaskPSSI(r.Phrase.PSSI()), golden.MaskPSSI(want)):
		phraseStatus = "EXACT"
	default:
		phraseStatus = "DIFF"
	}
	return gridStatus, phraseStatus, bpm
}
