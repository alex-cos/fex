package main

import "os"

// Set at build time, see the Makefile.
var (
	version   = "dev"
	buildDate = "unknown"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		// Cobra has already told the user what went wrong.
		os.Exit(1)
	}
}
