// Command lodge-window is Lodge's window: the same setup as the lodge
// command, without a terminal (ADR-0006, ADR-0020). It is a MyGo desktop
// app that loads GTK 4 at run time, so it builds without CGO.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/frostyard/lodge/internal/window"
)

// Set at build time with -ldflags "-X main.version=..." (see the Makefile).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
	builtBy = "local"
)

const usage = `Usage:
  lodge-window [OPTION…]

Options:
  -d, --dry-run   Check and report what each change would do, and change nothing.
  -v, --version   Print the version.
  -h, --help      Show this help.
`

func main() {
	log.SetFlags(0)
	opts := window.Options{Version: version}
	for _, arg := range os.Args[1:] {
		switch arg {
		case "-d", "--dry-run":
			opts.DryRun = true
		case "-v", "--version":
			fmt.Printf("lodge-window %s (commit %s, built %s by %s)\n", version, commit, date, builtBy)
			return
		case "-h", "--help":
			fmt.Print(usage)
			return
		default:
			fmt.Fprintf(os.Stderr, "lodge-window: unknown option %q\n\n%s", arg, usage)
			os.Exit(2)
		}
	}
	if err := window.Run(opts); err != nil {
		log.Printf("lodge-window: %v", err)
		os.Exit(1)
	}
}
