package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/DEADBA5E/CDB/cli"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/engines/go/beat/grid"
)

type app struct{ err, out io.Writer }

func New(stdout, stderr io.Writer) cli.Tool {
	a := app{err: stderr, out: stdout}
	return cli.Tool{
		About:    "deadbea7 analyzes DJ tracks: beat grid, BPM, key, phrases, cues, loudness and waveforms.",
		Commands: []cli.Command{closing(a.analyze()), a.compare(), a.use()},
		Name:     "deadbea7",
		Notes:    "SRC is a music folder, an audio file or a .cdb library or sidecar (default: the current\nfolder). Results are saved in the .cdb.",
		Usage:    "[SRC...]",
	}
}

func closing(c cli.Command) cli.Command {
	run := c.Run
	c.Run = func(ctx context.Context, args []string) error {
		return errors.CombineErrors(run(ctx, args), analyze.Close())
	}
	return c
}

type bpmRange int

func bpmRangeFlag(fl *flag.FlagSet) *bpmRange {
	r := bpmRange(1)
	var names []string
	for i := range grid.BPMRangeList[1:] {
		names = append(names, bpmRange(i+1).String())
	}
	fl.Var(&r, "bpm-range", "MIN-MAX|tempo range, one of rekordbox's:\n"+strings.Join(names[:5], ", ")+",\n"+strings.Join(names[5:], ", "))
	return &r
}

func (r bpmRange) String() string {
	return fmt.Sprintf("%d-%d", grid.BPMRangeList[r][0], grid.BPMRangeList[r][1])
}

func (r *bpmRange) Set(v string) error {
	for i := range grid.BPMRangeList[1:] {
		if bpmRange(i+1).String() == v {
			*r = bpmRange(i + 1)
			return nil
		}
	}
	return errors.New("not one of rekordbox's BPM ranges")
}
