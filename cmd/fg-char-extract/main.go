// Command fg-char-extract extracts character sheets from a Fantasy Grounds
// db.xml file, or serves the local web UI with --serve.
package main

import (
	"os"

	"github.com/sdelrio/fg-char-extract/internal/cli"
)

// version is the build version. It defaults to dev; release builds inject the
// tag with -ldflags "-X main.version=<tag>", which targets this package.
var version = "dev"

func main() {
	os.Exit(cli.New(version).Run(os.Args[1:], os.Stdout, os.Stderr))
}
