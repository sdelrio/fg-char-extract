package main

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
)

var version = "dev"

func main() {
	os.Exit(mainRun(os.Args[1:], os.Stdout, os.Stderr))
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

// mainRun executes the CLI and returns the process exit code.
func mainRun(args []string, stdout, stderr io.Writer) int {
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

	if opts.serve {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		cfg := serverConfig{Addr: opts.addr, Dev: version == "dev"}
		if opts.fileSet {
			cfg.CampaignFile = opts.filename
		}
		if err := serveServer(ctx, cfg); err != nil {
			slog.Error("Server failed", "error", err)
			return 1
		}
		return 0
	}

	if err := run(opts.filename); err != nil {
		slog.Error("Execution failed", "error", err)
		return 1
	}
	return 0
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

func run(filename string) error {
	return parse(filename, writeCharacter)
}
