package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/DEADBA5E/CDB/cli"
	"github.com/DEADBA5E/CDB/source"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/backend/plugin"
	"github.com/DEADBA5E/DEADBEA7/library"
)

const jobCores = 3

func jobs() int { return max(1, runtime.NumCPU()/jobCores) }

func (a app) analyze() cli.Command {
	fl := cli.NewFlags("analyze")
	rng := bpmRangeFlag(fl)
	engines := engineList{analyze.Go}
	fl.Var(&engines, "engine", "NAMES|go, rekordbox or ml, or several separated by commas")
	force := fl.Bool("force", false, "analyze again, even if nothing changed")
	asJSON := fl.Bool("json", false, "analyze and print each result as JSON instead of saving it")
	return cli.Command{
		About: `Analyze the tracks that are new or changed since the last run and save the results.
Stop at any time; the next run continues.

A .cdb is updated in place. A folder uses the library in it or in a folder above it that
covers it, or else gets a new main.cdb. An audio file outside a library gets a sidecar
next to it, such as track.flac.cdb. Files and playlists that were added, changed or moved
are picked up first; tracks whose file is gone are kept.

A track's first analysis is its current one, which players use; "deadbea7 use" changes
it. When its file changes, the next analysis becomes current, unless a device import is.
A new -bpm-range applies to tracks as they are analyzed; use -force for the others.`,
		Args:  "[SRC...]",
		Flags: fl,
		Run: func(ctx context.Context, args []string) error {
			o := analyze.Options{BPMRange: int(*rng)}
			if *asJSON {
				if len(engines) > 1 {
					return cli.UsageError("analyze: -json takes one engine")
				}
				if err := engines.check(ctx); err != nil {
					return err
				}
				o.Backend = engines[0]
				return a.print(ctx, args, o)
			}
			return a.save(ctx, args, engines, library.Options{Analyze: o, Force: *force, Jobs: jobs()})
		},
		Summary: "Analyze what is new or changed",
	}
}

func (a app) save(ctx context.Context, args []string, engines engineList, o library.Options) error {
	targets, err := source.Resolve(ctx, args)
	if err != nil {
		return err
	}
	if err := engines.check(ctx); err != nil {
		return err
	}
	var failed int
	for _, t := range targets {
		n, err := a.saveTarget(ctx, t, engines, o)
		if err != nil {
			return err
		}
		failed += n
	}
	if failed > 0 {
		return cli.ErrReported
	}
	return nil
}

func (a app) saveTarget(ctx context.Context, t source.Source, engines engineList, o library.Options) (failed int, err error) {
	db, changes, err := t.Sync(ctx)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	for _, err := range changes.Skipped {
		failed++
		fmt.Fprintln(a.err, "deadbea7: skipped:", err)
	}
	fmt.Fprintln(a.out, t.Library)
	if changes.Any() {
		fmt.Fprintf(a.out, "  %d files added, %d changed, %d moved, %d missing, %d playlists updated\n", changes.Added, changes.Changed, changes.Moved, changes.Missing, changes.Playlists)
	}
	o.Scopes = t.Scopes
	for _, e := range engines {
		o.Analyze.Backend = e
		var done, bad int
		err := library.Analyze(ctx, db, t.Root, o, func(r library.Outcome) {
			done++
			if r.Err != nil {
				bad++
				fmt.Fprintf(a.err, "deadbea7: %s: %v\n", r.Track.Path, r.Err)
				return
			}
			fmt.Fprintf(a.out, "  %s %d/%d %s\n", e, done, r.Of, r.Track.Path)
		})
		if err != nil {
			return failed, err
		}
		all, err := library.Tracks(ctx, db, t.Scopes)
		if err != nil {
			return failed, err
		}
		fmt.Fprintf(a.out, "  %s: %d analyzed, %d failed, %d up to date\n", e, done-bad, bad, len(all)-done)
		failed += bad
	}
	return failed, nil
}

func (a app) print(ctx context.Context, args []string, o analyze.Options) error {
	files, err := audioFiles(ctx, args)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(a.out)
	var failed int
	results := analyzeAll(ctx, files, o)
	for i, path := range files {
		res := <-results[i]
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if res.err != nil {
			fmt.Fprintf(a.err, "deadbea7: %s: %v\n", path, res.err)
			failed++
			continue
		}
		if err := enc.Encode(res.r); err != nil {
			return err
		}
	}
	if failed > 0 {
		return cli.ErrReported
	}
	return nil
}

type analysis struct {
	err error
	r   *analyze.Result
}

func analyzeAll(ctx context.Context, paths []string, o analyze.Options) []chan analysis {
	results := make([]chan analysis, len(paths))
	for i := range results {
		results[i] = make(chan analysis, 1)
	}
	sem := make(chan struct{}, jobs())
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

func audioFiles(ctx context.Context, args []string) ([]string, error) {
	var files []string
	for _, src := range source.OrCurrent(args) {
		st, err := os.Stat(src)
		if err != nil {
			return nil, errors.Wrap(err, "analyze")
		}
		if !st.IsDir() && !source.IsLibrary(src) {
			files = append(files, src)
			continue
		}
		found, err := filesIn(ctx, src, st.IsDir())
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, errors.Newf("analyze: no audio files in %s", src)
		}
		files = append(files, found...)
	}
	return files, nil
}

type engineList []analyze.Backend

func (l engineList) check(ctx context.Context) error {
	for _, e := range l {
		_, err := library.NewSource(ctx, e)
		if errors.Is(err, plugin.ErrNotFound) {
			found := append(slices.Collect(maps.Keys(plugin.List())), string(analyze.Go))
			slices.Sort(found)
			return errors.Wrapf(err, "no %s engine; found %s", e, strings.Join(slices.Compact(found), ", "))
		}
		if err != nil {
			return errors.Wrapf(err, "%s engine", e)
		}
	}
	return nil
}

func (l engineList) String() string {
	names := make([]string, len(l))
	for i, e := range l {
		names[i] = string(e)
	}
	return strings.Join(names, ",")
}

func (l *engineList) Set(v string) error {
	*l = nil
	for _, name := range strings.Split(v, ",") {
		e := analyze.Backend(strings.TrimSpace(name))
		if e == "" || strings.ContainsAny(string(e), string(filepath.Separator)) {
			return errors.Newf("no engine name in %q", v)
		}
		if !slices.Contains(*l, e) {
			*l = append(*l, e)
		}
	}
	return nil
}
