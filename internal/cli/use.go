package cli

import (
	"context"
	"fmt"

	"github.com/DEADBA5E/CDB/cli"
	"github.com/DEADBA5E/CDB/source"
	"github.com/cockroachdb/errors"

	"github.com/DEADBA5E/DEADBEA7/analyze"
	"github.com/DEADBA5E/DEADBEA7/library"
)

func (a app) use() cli.Command {
	return cli.Command{
		About: `Make an engine's saved results the current ones, which players use, for every track in
SRC. A track inside a library can be given by its audio file. ENGINE is go, rekordbox or
ml, or imported for the analysis that came with a device import. Nothing is analyzed.`,
		Args:    "ENGINE [SRC...]",
		Flags:   cli.NewFlags("use"),
		MinArgs: 1,
		Run: func(ctx context.Context, args []string) error {
			targets, err := source.Resolve(ctx, args[1:])
			if err != nil {
				return err
			}
			var used int
			for _, t := range targets {
				db, err := t.Open(ctx)
				if err != nil {
					return outdated(ctx, t.Library, err)
				}
				n, without, err := library.Use(ctx, db, library.ProviderOf(analyze.Backend(args[0])), args[0] == library.Imported, t.Scopes)
				if err := errors.CombineErrors(err, db.Close()); err != nil {
					return err
				}
				fmt.Fprintf(a.out, "%s: %s is current for %d tracks; %d have no result from it\n", t.Library, args[0], n, without)
				used += n
			}
			if used == 0 && args[0] == library.Imported {
				return errors.New("no results came with a device import")
			}
			if used == 0 {
				return errors.Newf("no results from %s; run \"deadbea7 analyze -engine %s\" first", args[0], args[0])
			}
			return nil
		},
		Summary: "Choose which engine's results are current",
	}
}
