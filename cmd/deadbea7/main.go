package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/DEADBA5E/DEADBEA7/internal/assets"
	"github.com/cockroachdb/errors"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "deadbea7:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] != "assets" {
		return errors.New("usage: deadbea7 assets [-app rekordbox.app] [-out dir]")
	}
	fl := flag.NewFlagSet("assets", flag.ContinueOnError)
	app := fl.String("app", assets.DefaultApp, "rekordbox 7 app bundle to read the assets from")
	out := fl.String("out", "internal/assets/files", "directory to write the asset pack to")
	if err := fl.Parse(args[1:]); err != nil {
		return err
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
