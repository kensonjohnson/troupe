// Command troupe runs shell commands concurrently.
package main

import (
	"os"

	"github.com/kensonjohnson/troupe/internal/cli"
)

// version is set for release builds with -ldflags.
var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, version))
}
