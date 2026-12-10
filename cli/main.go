// Command chainee is the client for the chainee platform.
package main

import (
	"fmt"
	"os"

	"chainee.org/chainee/cli/internal/cmd"
)

func main() {
	if err := cmd.Execute(version, commit, date); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// set by the linker at build time
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)
