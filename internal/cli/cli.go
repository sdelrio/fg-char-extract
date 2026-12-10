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
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/logging"
	"github.com/sdelrio/fg-char-extract/internal/server"
)

// CLI executes one command line and reports the outcome through an exit code.
type CLI struct {
	// Version is the build version printed by --version and rendered in the
	// UI footer. A release tag such as fg-char-extract-v0.3.0 is displayed as
	// v0.3.0; the value "dev" selects the development cache policy.
	Version string

	// Serve starts the local UI and blocks until ctx is cancelled.
	Serve func(ctx context.Context, cfg server.Config) error

	// Extract writes every character of a campaign file to the working
	// directory.
	Extract func(filename string, log logging.Logger) error
}

// New returns a CLI wired to the real server and extraction.
func New(version string) *CLI {
	return &CLI{
		Version: version,
		Serve:   server.Serve,
		Extract: extractToWorkingDir,
	}
}

// extractToWorkingDir loads and validates the whole campaign before writing
// anything, so a wrong file, an empty campaign, or duplicate IDs fail without
// partial output. Each character is written to the working directory under its
// default filename; the prefix is the campaign file's stem, matching server
// mode. Each write emits one Info record on the injected logger.
func extractToWorkingDir(filename string, log logging.Logger) error {
	campaign, err := character.LoadCampaign(filename)
	if err != nil {
		return err
	}

	base := character.CampaignStem(campaign.Path)
	for i := range campaign.Characters {
		c := &campaign.Characters[i]
		name := character.Filename(base, c)
		if err := character.WriteFile(".", name, c); err != nil {
			return err
		}
		log.Info().Str("filename", name).Msg("Character extracted successfully")
	}
	return nil
}

// Run executes the CLI and returns the process exit code: 0 on success, 2 for
// a usage error, and 1 for any other failure.
func (c *CLI) Run(args []string, stdout, stderr io.Writer) int {
	version := normalizeVersion(c.Version)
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
		fmt.Fprintf(stdout, "fg-char-extract version %s\n", version)
		return 0
	}

	log := logging.New(stdout, stderr)

	if opts.serve {
		// Signals are only handled in server mode; a CLI extraction keeps
		// the default interrupt behavior.
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		cfg := server.Config{
			Addr:    opts.addr,
			Dev:     version == "dev",
			Version: version,
			Logger:  log,
		}
		if opts.fileSet {
			cfg.CampaignFile = opts.filename
		}
		if err := c.Serve(ctx, cfg); err != nil {
			log.Error().Err(err).Msg("Server failed")
			return 1
		}
		return 0
	}

	if err := c.Extract(opts.filename, log); err != nil {
		log.Error().Err(err).Msg("Execution failed")
		return 1
	}
	return 0
}

// normalizeVersion reports the short release version. Release builds inject the
// release tag (for example fg-char-extract-v0.3.0), but the CLI and the UI
// footer only need the semver part. A component prefix is stripped; "dev" and
// values that already start with a version are returned unchanged.
func normalizeVersion(version string) string {
	if version == "dev" {
		return version
	}
	if i := strings.LastIndex(version, "-v"); i >= 0 {
		short := version[i+1:]
		if len(short) > 1 && short[0] == 'v' && short[1] >= '0' && short[1] <= '9' {
			return short
		}
	}
	return version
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
