package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/cockroachdb/errors"
)

const usage = `usage:
  deadbea7 analyze [-backend go|rekordbox] [-j N] [-range N] [-tags] [-waveform] [-no-key] [-no-phrase] [-no-cue] [-no-loudness] [-prior-key K] FILE...
  deadbea7 compare [-range N] FILE...
  deadbea7 corpus [-db master.db] [-share DIR] [-n N] [-seed S]
  deadbea7 assets [-app rekordbox.app] [-out DIR]`

var errReported = errors.New("errors reported per file")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:])
	stop()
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
	case "assets":
		return assetsCmd(args[1:])
	case "compare":
		return compareCmd(ctx, args[1:])
	case "corpus":
		return corpusCmd(ctx, args[1:])
	}
	return errors.New(usage)
}
