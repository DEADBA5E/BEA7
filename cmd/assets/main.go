package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DEADBA5E/DEADBEA7/assets"
	"github.com/cockroachdb/errors"
)

func main() {
	app := flag.String("app", assets.DefaultApp, "rekordbox 7 app bundle to read from")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: assets [-app APP] DIR\n\nCopies rekordbox's model weights and tables to DIR, for RB_ASSETS=DIR.")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*app, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "assets:", err)
		os.Exit(1)
	}
}

func run(app, out string) error {
	p, err := assets.OpenApp(app)
	if err != nil {
		return err
	}
	bad, err := assets.Export(p, out)
	if err != nil {
		return err
	}
	for _, m := range bad {
		fmt.Fprintf(os.Stderr, "assets: %s: digest %s differs from the verified rekordbox 7.2.14 asset\n", m.Name, m.Digest)
	}
	if len(bad) > 0 {
		return errors.Newf("%d file(s) differ from the verified assets; results may not match rekordbox", len(bad))
	}
	fmt.Fprintf(os.Stderr, "assets: wrote the asset pack to %s\n", out)
	return nil
}
