package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
)

const usage = `usage:
  deadbea7 analyze [-backend go|rekordbox] [-j N] [-range N] [-tags] [-waveform] [-no-key] [-no-phrase] [-no-cue] [-no-loudness] [-prior-key K] [-stage STAGE=BACKEND]... [-cache] FILE...
  deadbea7 compare [-a go] [-b rekordbox] [-range N] FILE...
  deadbea7 backends
  deadbea7 corpus [-db master.db] [-share DIR] [-n N] [-seed S]
  deadbea7 library [-again] [-backend go] [-j N] [-range N] [-select=false] LIBRARY.cdb ROOT
  deadbea7 assets [-app rekordbox.app] [-out DIR]`

var errReported = errors.New("errors reported per file")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
	if cerr := analyze.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		if !errors.Is(err, errReported) {
			fmt.Fprintln(os.Stderr, "deadbea7:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "analyze":
		return analyzeCmd(ctx, args[1:])
	case "backends":
		return backendsCmd(ctx, args[1:])
	case "assets":
		return assetsCmd(args[1:])
	case "compare":
		return compareCmd(ctx, args[1:])
	case "library":
		return libraryCmd(ctx, args[1:])
	case "corpus":
		return corpusCmd(ctx, args[1:])
	}
	return errors.New(usage)
}
