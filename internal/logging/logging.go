// Package logging builds the diagnostic logger: human-readable ConsoleWriter
// output, level routing to stdout/stderr, and terminal-aware color. It owns no
// process-global state, so tests can build isolated loggers around buffers.
package logging

import (
	"io"
	"os"

	"github.com/rs/zerolog"
	"golang.org/x/term"
)

// Options configures NewWithOptions. The zero value selects the Info level,
// auto-detected per-stream color, and the process environment.
type Options struct {
	// Level is the minimum emitted level. nil means Info.
	Level *zerolog.Level

	// Env reads environment variables. nil means os.LookupEnv.
	Env func(string) (string, bool)

	// StdoutColor and StderrColor force color for that stream when set. nil
	// auto-detects: color only on a terminal, and only when NO_COLOR,
	// CLICOLOR=0, and TERM=dumb do not disable it.
	StdoutColor *bool
	StderrColor *bool
}

// New returns the Info-level logger used by the CLI. Debug/Info records go to
// stdout; Warn/Error records go to stderr. Terminals get colored output while
// redirected, piped, and CI output stays plain.
func New(stdout, stderr io.Writer) zerolog.Logger {
	return NewWithOptions(stdout, stderr, Options{})
}

// NewWithOptions builds a logger without touching package-level state.
func NewWithOptions(stdout, stderr io.Writer, opts Options) zerolog.Logger {
	env := opts.Env
	if env == nil {
		env = os.LookupEnv
	}

	level := zerolog.InfoLevel
	if opts.Level != nil {
		level = *opts.Level
	}

	writer := splitWriter{
		stdout: consoleWriter(stdout, streamColor(stdout, opts.StdoutColor, env)),
		stderr: consoleWriter(stderr, streamColor(stderr, opts.StderrColor, env)),
	}

	return zerolog.New(writer).Level(level).With().Timestamp().Logger()
}

// consoleWriter keeps the documented human-readable format and colors levels
// only when the stream itself allows it.
func consoleWriter(out io.Writer, color bool) zerolog.ConsoleWriter {
	return zerolog.ConsoleWriter{Out: out, NoColor: !color}
}

// splitWriter routes records by level. zerolog.MultiLevelWriter duplicates
// every record, so it cannot express this contract.
type splitWriter struct {
	stdout io.Writer
	stderr io.Writer
}

func (w splitWriter) Write(p []byte) (int, error) {
	return w.stdout.Write(p)
}

func (w splitWriter) WriteLevel(level zerolog.Level, p []byte) (int, error) {
	if level >= zerolog.WarnLevel {
		return w.stderr.Write(p)
	}
	return w.stdout.Write(p)
}

// streamColor resolves color for one stream. An explicit override wins so
// tests and embedders stay deterministic; otherwise the environment can
// disable color and only a real terminal enables it.
func streamColor(w io.Writer, override *bool, env func(string) (string, bool)) bool {
	if override != nil {
		return *override
	}
	if !colorAllowed(env) {
		return false
	}
	return isTerminal(w)
}

// colorAllowed applies the conventional opt-outs: NO_COLOR (any value),
// CLICOLOR=0, and TERM=dumb.
func colorAllowed(env func(string) (string, bool)) bool {
	if _, ok := env("NO_COLOR"); ok {
		return false
	}
	if value, ok := env("CLICOLOR"); ok && value == "0" {
		return false
	}
	if value, ok := env("TERM"); ok && value == "dumb" {
		return false
	}
	return true
}

// isTerminal reports whether w is an interactive terminal file.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}
