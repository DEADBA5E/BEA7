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
	"github.com/DEADBA5E/DEADBEA7/backend"
	"github.com/cockroachdb/errors"
)

func analyzeCmd(ctx context.Context, args []string) error {
	fl := flag.NewFlagSet("analyze", flag.ContinueOnError)
	name := fl.String("backend", string(analyze.Go), "go (pure Go, built in), rekordbox (the installed app's own code, macOS arm64) or any installed deadbea7-backend-NAME plugin")
	jobs := fl.Int("j", 1, "files to analyze at the same time (output stays in argument order)")
	noCue := fl.Bool("no-cue", false, "skip auto cues")
	noKey := fl.Bool("no-key", false, "skip key analysis")
	noLoudness := fl.Bool("no-loudness", false, "skip loudness and auto gain")
	noPhrase := fl.Bool("no-phrase", false, "skip phrase analysis")
	priorKey := fl.Int("prior-key", 0, "key code the track had before analysis (PSSI header byte 0x1d; 0 = fresh import)")
	rng := fl.Int("range", 1, "BPM range index (1 = 70-180, 2 = 48-95, 3 = 58-115, ... 10 = 128-255)")
	tags := fl.Bool("tags", false, "include the base64 ANLZ tags (PQTZ, PQT2, PSSI)")
	wave := fl.Bool("waveform", false, "analyze the waveforms and include their base64 ANLZ tags (PWAV, PWV2-PWV7, PWVC)")
	cache := fl.Bool("cache", false, "keep stage results in the user cache directory and reuse them (runs stage by stage)")
	stages := map[backend.Stage]analyze.Backend{}
	fl.Func("stage", "STAGE=BACKEND: run one stage (decode, beats, key, phrase, cues, waveform, loudness) on another backend; repeatable",
		func(v string) error {
			st, be, ok := strings.Cut(v, "=")
			if !ok || be == "" {
				return errors.Newf("-stage %q: want STAGE=BACKEND", v)
			}
			s, err := backend.ParseStage(st)
			if err != nil {
				return err
			}
			stages[s] = analyze.Backend(be)
			return nil
		})
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() == 0 {
		return errors.New(usage)
	}
	o := analyze.Options{BPMRange: *rng, Backend: analyze.Backend(*name), NoCue: *noCue, NoKey: *noKey, NoLoudness: *noLoudness,
		NoPhrase: *noPhrase, NoWaveform: !*wave, PriorKey: *priorKey, Stages: stages}
	if b, ok := stages[backend.Decode]; ok {
		o.Backend = b
		delete(stages, backend.Decode)
	}
	if *cache {
		c, err := backend.DefaultCache()
		if err != nil {
			return err
		}
		o.Cache = c
	}
	enc := json.NewEncoder(os.Stdout)
	var failed int
	results := analyzeAll(ctx, fl.Args(), o, *jobs)
	for i, path := range fl.Args() {
		res := <-results[i]
		r, err := res.r, res.err
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(os.Stderr, "deadbea7: %s: %v\n", path, err)
			failed++
			continue
		}
		if !*tags {
			r.Tags.PQT2, r.Tags.PQTZ, r.Tags.PSSI = nil, nil, nil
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

type analysis struct {
	err error
	r   *analyze.Result
}

func analyzeAll(ctx context.Context, paths []string, o analyze.Options, jobs int) []chan analysis {
	results := make([]chan analysis, len(paths))
	for i := range results {
		results[i] = make(chan analysis, 1)
	}
	sem := make(chan struct{}, max(jobs, 1))
	go func() {
		for i, path := range paths {
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[i] <- analysis{err: ctx.Err()}
				continue
			}
			go func() {
				defer func() { <-sem }()
				r, err := analyze.File(ctx, path, o)
				results[i] <- analysis{err: err, r: r}
			}()
		}
	}()
	return results
}

func compareCmd(ctx context.Context, args []string) error {
	fl := flag.NewFlagSet("compare", flag.ContinueOnError)
	a := fl.String("a", string(analyze.Go), "first backend")
	b := fl.String("b", string(analyze.Rekordbox), "second backend")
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
		for i, be := range []analyze.Backend{analyze.Backend(*a), analyze.Backend(*b)} {
			if rs[i], err = analyze.File(ctx, path, analyze.Options{BPMRange: *rng, Backend: be}); err != nil {
				err = errors.Wrapf(err, "%s backend", be)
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
			fmt.Fprintf(os.Stderr, "deadbea7: %s: %s and %s differ in %s\n", path, *a, *b, strings.Join(bad, ", "))
		}
	}
	if differ > 0 {
		return errReported
	}
	return nil
}
