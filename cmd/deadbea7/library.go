package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	cdb "github.com/DEADBA5E/CDB"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/library"
)

func libraryCmd(ctx context.Context, args []string) error {
	fl := flag.NewFlagSet("library", flag.ContinueOnError)
	again := fl.Bool("again", false, "analyze every track again, replacing this backend's earlier analyses")
	name := fl.String("backend", string(analyze.Go), "backend that analyzes the tracks")
	jobs := fl.Int("j", 1, "tracks to analyze at the same time")
	sel := fl.Bool("select", true, "make this each track's selected analysis; false keeps it alongside for comparison")
	rng := fl.Int("range", 1, "BPM range index")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 2 {
		return errors.New(usage)
	}
	if _, err := os.Stat(fl.Arg(0)); err != nil {
		return errors.Wrap(err, "library")
	}
	db, err := cdb.Open(ctx, fl.Arg(0))
	if err != nil {
		return err
	}
	defer db.Close()
	var done, failed int
	err = library.Analyze(ctx, db, fl.Arg(1), library.Options{Again: *again, Analyze: analyze.Options{BPMRange: *rng, Backend: analyze.Backend(*name)}, Jobs: *jobs, Select: *sel}, func(o library.Outcome) {
		if o.Err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "deadbea7: %s: %v\n", o.Track.Path, o.Err)
			return
		}
		done++
		fmt.Println(o.Track.Path)
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "analyzed %d tracks, %d failed\n", done, failed)
	if failed > 0 {
		return errReported
	}
	return nil
}
