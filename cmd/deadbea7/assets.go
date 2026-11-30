package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/cockroachdb/errors"
)

func assetsCmd(args []string) error {
	fl := flag.NewFlagSet("assets", flag.ContinueOnError)
	app := fl.String("app", assets.DefaultApp, "rekordbox 7 app bundle to read the assets from")
	out := fl.String("out", "", "directory to write the asset pack to (required)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("assets: -out is required")
	}
	p, err := assets.OpenApp(*app)
	if err != nil {
		return err
	}
	bad, err := assets.Export(p, *out)
	if err != nil {
		return err
	}
	for _, m := range bad {
		fmt.Fprintf(os.Stderr, "deadbea7: %s: digest %s differs from the verified rekordbox 7.2.14 asset\n", m.Name, m.Digest)
	}
	if len(bad) > 0 {
		return errors.Newf("%d file(s) differ from the verified assets; results may not match rekordbox", len(bad))
	}
	fmt.Fprintf(os.Stderr, "deadbea7: wrote the asset pack to %s\n", *out)
	return nil
}
