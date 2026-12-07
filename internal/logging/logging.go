// Package logging builds the diagnostic logger: human-readable console
// output, level routing to stdout/stderr, and terminal-aware color. It owns no
// process-global state, so tests can build isolated loggers around buffers.
//
// The logger is deliberately self-contained. A general-purpose logging
// framework linked about 300 KB of JSON reflection code that the binary never
// calls at runtime, so release builds pay for it in size only.
package logging

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

// Level is the minimum emitted severity. Debug and Info records go to stdout;
// Warn and Error records go to stderr.
type Level int8

const (
	DebugLevel Level = iota
	InfoLevel
	WarnLevel
	ErrorLevel
)

// console line parts, mirroring the conventional zerolog look.
const (
	colorRed      = 31
	colorGreen    = 32
	colorYellow   = 33
	colorCyan     = 36
	colorDarkGray = 90
	colorBold     = 1
)

// tag returns the three-letter level marker used on console lines.
func (l Level) tag() string {
	switch l {
	case DebugLevel:
		return "DBG"
	case InfoLevel:
		return "INF"
	case WarnLevel:
		return "WRN"
	case ErrorLevel:
		return "ERR"
	default:
		return "???"
	}
}

// color returns the ANSI color for the level marker.
func (l Level) color() int {
	switch l {
	case DebugLevel, WarnLevel:
		return colorYellow
	case InfoLevel:
		return colorGreen
	case ErrorLevel:
		return colorRed
	default:
		return 0
	}
}

// Options configures NewWithOptions. The zero value selects the Info level,
// auto-detected per-stream color, and the process environment.
type Options struct {
	// Level is the minimum emitted level. nil means Info.
	Level *Level

	// Env reads environment variables. nil means os.LookupEnv.
	Env func(string) (string, bool)

	// StdoutColor and StderrColor force color for that stream when set. nil
	// auto-detects: color only on a terminal, and only when NO_COLOR,
	// CLICOLOR=0, and TERM=dumb do not disable it.
	StdoutColor *bool
	StderrColor *bool
}

// Logger writes human-readable diagnostic records. The zero value is silent.
type Logger struct {
	stdout *sink
	stderr *sink
	level  Level
}

// sink is one output stream and its resolved color policy.
type sink struct {
	out   io.Writer
	color bool
}

// New returns the Info-level logger used by the CLI. Debug/Info records go to
// stdout; Warn/Error records go to stderr. Terminals get colored output while
// redirected, piped, and CI output stays plain.
func New(stdout, stderr io.Writer) Logger {
	return NewWithOptions(stdout, stderr, Options{})
}

// NewWithOptions builds a logger without touching package-level state.
func NewWithOptions(stdout, stderr io.Writer, opts Options) Logger {
	env := opts.Env
	if env == nil {
		env = os.LookupEnv
	}

	level := InfoLevel
	if opts.Level != nil {
		level = *opts.Level
	}

	return Logger{
		stdout: &sink{out: stdout, color: streamColor(stdout, opts.StdoutColor, env)},
		stderr: &sink{out: stderr, color: streamColor(stderr, opts.StderrColor, env)},
		level:  level,
	}
}

// Debug starts a record at the debug level.
func (l Logger) Debug() *Event { return &Event{logger: l, level: DebugLevel} }

// Info starts a record at the info level.
func (l Logger) Info() *Event { return &Event{logger: l, level: InfoLevel} }

// Warn starts a record at the warn level.
func (l Logger) Warn() *Event { return &Event{logger: l, level: WarnLevel} }

// Error starts a record at the error level.
func (l Logger) Error() *Event { return &Event{logger: l, level: ErrorLevel} }

// Event accumulates one record's fields until Msg writes it.
type Event struct {
	logger Logger
	level  Level
	fields []field
	msg    string
}

// field is one key/value pair appended to a record. Raw fields are already
// encoded (for example a JSON array) and are written without extra quoting.
type field struct {
	key   string
	value string
	raw   bool
}

// Str adds a string field.
func (e *Event) Str(key, value string) *Event {
	e.fields = append(e.fields, field{key: key, value: value})
	return e
}

// Int adds an integer field.
func (e *Event) Int(key string, value int) *Event {
	e.fields = append(e.fields, field{key: key, value: strconv.Itoa(value)})
	return e
}

// Strs adds a string array field rendered as a JSON array.
func (e *Event) Strs(key string, values []string) *Event {
	var b strings.Builder
	b.WriteByte('[')
	for i, value := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(jsonString(value))
	}
	b.WriteByte(']')
	e.fields = append(e.fields, field{key: key, value: b.String(), raw: true})
	return e
}

// Err adds the conventional error field. A nil error is ignored.
func (e *Event) Err(err error) *Event {
	if err == nil {
		return e
	}
	e.fields = append(e.fields, field{key: "error", value: err.Error()})
	return e
}

// Msg writes the record with its message.
func (e *Event) Msg(msg string) {
	e.msg = msg
	e.logger.write(e)
}

// write renders one record to its stream. The whole line is written with a
// single call so concurrent records cannot interleave.
func (l Logger) write(e *Event) {
	if l.stdout == nil || l.stderr == nil || e.level < l.level {
		return
	}

	s := l.stdout
	if e.level >= WarnLevel {
		s = l.stderr
	}
	if s.out == nil {
		return
	}

	var b strings.Builder
	b.WriteString(colorize(time.Now().Format(time.Kitchen), colorDarkGray, s.color))
	b.WriteByte(' ')
	b.WriteString(colorize(e.level.tag(), e.level.color(), s.color))
	if e.msg != "" {
		b.WriteByte(' ')
		b.WriteString(colorize(e.msg, messageColor(e.level), s.color))
	}
	writeFields(&b, e.fields, s.color)
	b.WriteByte('\n')

	_, _ = io.WriteString(s.out, b.String())
}

// writeFields appends ` key=value` pairs, alphabetically ordered with the
// conventional error field first.
func writeFields(b *strings.Builder, fields []field, color bool) {
	if len(fields) == 0 {
		return
	}

	ordered := make([]field, len(fields))
	copy(ordered, fields)
	slices.SortFunc(ordered, func(a, b field) int {
		if a.key == b.key {
			return 0
		}
		if a.key == "error" {
			return -1
		}
		if b.key == "error" {
			return 1
		}
		return strings.Compare(a.key, b.key)
	})

	for _, f := range ordered {
		b.WriteByte(' ')
		nameColor := colorCyan
		valueColor := 0
		if f.key == "error" {
			nameColor = colorRed
			valueColor = colorRed
		}
		b.WriteString(colorize(f.key+"=", nameColor, color))

		value := f.value
		if !f.raw && needsQuote(value) {
			value = strconv.Quote(value)
		}
		b.WriteString(colorize(value, valueColor, color))
	}
}

// messageColor bolds informational and above messages and leaves debug plain.
func messageColor(level Level) int {
	if level == DebugLevel {
		return 0
	}
	return colorBold
}

// needsQuote reports whether a value must be quoted to stay unambiguous.
func needsQuote(s string) bool {
	for i := range len(s) {
		c := s[i]
		if c < 0x20 || c > 0x7e || c == ' ' || c == '\\' || c == '"' {
			return true
		}
	}
	return false
}

// jsonString encodes one string as a JSON string literal without pulling in
// encoding/json (which is what the old dependency linked by accident).
func jsonString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// colorize wraps s in an ANSI color unless disabled or unset.
func colorize(s string, color int, enabled bool) string {
	if !enabled || color == 0 {
		return s
	}
	return fmt.Sprintf("\x1b[%dm%s\x1b[0m", color, s)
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
