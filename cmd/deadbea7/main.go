package main

import (
	"os"

	"github.com/DEADBA5E/DEADBEA7/internal/cli"
)

func main() {
	os.Exit(cli.New(os.Stdout, os.Stderr).Main())
}
