// Package cli runs one command line: flag parsing, version and usage output,
// CLI extraction, and the --serve handoff. Run returns a process exit code
// instead of exiting, so the orchestration can be tested in process.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/server"
)

// CLI executes one command line and reports the outcome through an exit code.
type CLI struct {
	// Version is the build version printed by --version and rendered in the
	// UI footer. The value "dev" selects the development cache policy.
	Version string

	// Serve starts the local UI and blocks until ctx is cancelled.
	Serve func(ctx context.Context, cfg server.Config) error

	// Extract writes every character of a campaign file to the working
	// directory.
	Extract func(filename string) error
}

// New returns a CLI wired to the real server and extraction.
func New(version string) *CLI {
	return &CLI{
		Version: version,
		Serve:   server.Serve,
		Extract: extractToWorkingDir,
	}
}

// extractToWorkingDir keeps the CLI behavior: parse the file and write each
// character to the working directory under its default filename. The default
// prefix is the campaign file's stem, matching server mode.
func extractToWorkingDir(filename string) error {
	base := character.CampaignBase(filename)
	return character.Parse(filename, func(c *character.Character) error {
		return character.WriteToWorkingDir(base, c)
	})
}

// Run executes the CLI and returns the process exit code: 0 on success, 2 for
// a usage error, and 1 for any other failure.
func (c *CLI) Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return 0
		}
		fmt.Fprintln(stderr, err)
		printUsage(stderr)
		return 2
	}

	if opts.version {
		fmt.Fprintf(stdout, "fg-char-extract version %s\n", c.Version)
		return 0
	}

	if opts.serve {
		// Signals are only handled in server mode; a CLI extraction keeps
		// the default interrupt behavior.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		cfg := server.Config{Addr: opts.addr, Dev: c.Version == "dev", Version: c.Version}
		if opts.fileSet {
			cfg.CampaignFile = opts.filename
		}
		if err := c.Serve(ctx, cfg); err != nil {
			slog.Error("Server failed", "error", err)
			return 1
		}
		return 0
	}

	if err := c.Extract(opts.filename); err != nil {
		slog.Error("Execution failed", "error", err)
		return 1
	}
	return 0
}

// cliOptions is the parsed command line.
type cliOptions struct {
	filename string
	fileSet  bool
	serve    bool
	addr     string
	addrSet  bool
	version  bool
}

// parseArgs parses flags and the optional filename. It returns flag.ErrHelp for
// --help/-h so the caller can print usage without treating it as a failure.
func parseArgs(args []string) (cliOptions, error) {
	opts := cliOptions{filename: "db.xml"}

	fs := flag.NewFlagSet("fg-char-extract", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&opts.serve, "serve", false, "")
	fs.BoolVar(&opts.serve, "s", false, "")
	fs.StringVar(&opts.addr, "addr", "", "")
	fs.BoolVar(&opts.version, "version", false, "")
	fs.BoolVar(&opts.version, "v", false, "")

	if err := fs.Parse(args); err != nil {
		return cliOptions{}, err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "addr" {
			opts.addrSet = true
		}
	})

	// Version precedence: skip input and server validation entirely.
	if opts.version {
		return opts, nil
	}

	rest := fs.Args()
	if len(rest) > 1 {
		return cliOptions{}, fmt.Errorf(
			"usage: expected at most one filename, got %d", len(rest))
	}
	if len(rest) == 1 {
		opts.filename = rest[0]
		opts.fileSet = true
	}

	if opts.addrSet && !opts.serve {
		return cliOptions{}, errors.New("usage: --addr requires --serve")
	}

	return opts, nil
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: fg-char-extract [flags] [filename]

Extract characters from a Fantasy Grounds db.xml file, or serve the local UI.

Flags:
  -s, --serve           Start the local web UI instead of CLI extraction
      --addr string     Listen address (default: scan 127.0.0.1:8080-9090)
  -v, --version         Print version and exit
  -h, --help            Print usage and exit
`)
}
