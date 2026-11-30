package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/cockroachdb/errors"
)

func analyzeCmd(ctx context.Context, args []string) error {
	fl := flag.NewFlagSet("analyze", flag.ContinueOnError)
	backend := fl.String("backend", string(analyze.Go), "go (pure Go) or rekordbox (the installed app's own code, macOS arm64)")
	noCue := fl.Bool("no-cue", false, "skip auto cues")
	noKey := fl.Bool("no-key", false, "skip key analysis")
	noPhrase := fl.Bool("no-phrase", false, "skip phrase analysis")
	priorKey := fl.Int("prior-key", 0, "key code the track had before analysis (PSSI header byte 0x1d; 0 = fresh import)")
	rng := fl.Int("range", 1, "BPM range index (1 = 70-180, 2 = 48-95, 3 = 58-115, ... 10 = 128-255)")
	tags := fl.Bool("tags", false, "include the base64 ANLZ tags (PQTZ, PQT2, PSSI)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() == 0 {
		return errors.New(usage)
	}
	o := analyze.Options{BPMRange: *rng, Backend: analyze.Backend(*backend), NoCue: *noCue, NoKey: *noKey, NoPhrase: *noPhrase,
		PriorKey: *priorKey}
	enc := json.NewEncoder(os.Stdout)
	var failed int
	for _, path := range fl.Args() {
		r, err := analyze.File(ctx, path, o)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(os.Stderr, "deadbea7: %s: %v\n", path, err)
			failed++
			continue
		}
		if !*tags {
			r.Tags = analyze.Tags{}
		}
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	if failed > 0 {
		return errReported
	}
	return nil
}

func compareCmd(ctx context.Context, args []string) error {
	fl := flag.NewFlagSet("compare", flag.ContinueOnError)
	rng := fl.Int("range", 1, "BPM range index")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() == 0 {
		return errors.New(usage)
	}
	enc := json.NewEncoder(os.Stdout)
	var differ int
	for _, path := range fl.Args() {
		var rs [2]*analyze.Result
		var err error
		for i, b := range []analyze.Backend{analyze.Go, analyze.Rekordbox} {
			if rs[i], err = analyze.File(ctx, path, analyze.Options{BPMRange: *rng, Backend: b}); err != nil {
				err = errors.Wrapf(err, "%s backend", b)
				break
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(os.Stderr, "deadbea7: %s: %v\n", path, err)
			differ++
			continue
		}
		match := analyze.Compare(rs[0], rs[1])
		var bad []string
		for _, k := range slices.Sorted(maps.Keys(match)) {
			if !match[k] {
				bad = append(bad, k)
			}
		}
		if err := enc.Encode(map[string]any{"match": match, "path": path}); err != nil {
			return err
		}
		if len(bad) > 0 {
			differ++
			fmt.Fprintf(os.Stderr, "deadbea7: %s: go and rekordbox differ in %s\n", path, strings.Join(bad, ", "))
		}
	}
	if differ > 0 {
		return errReported
	}
	return nil
}
