// Command lodge is the command-line entry point of Lodge.
package main

import (
	"os"

	"github.com/frostyard/clix"
	"github.com/frostyard/lodge/cmd/lodge"
)

// Set at build time with -ldflags "-X main.version=..." (see the Makefile).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
	builtBy = "local"
)

func main() {
	app := clix.App{
		Version: version,
		Commit:  commit,
		Date:    date,
		BuiltBy: builtBy,
	}
	if err := app.Run(lodge.NewRootCmd()); err != nil {
		os.Exit(1)
	}
}
