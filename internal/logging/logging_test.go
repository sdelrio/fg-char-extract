package logging_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/logging"
)

// levelPtr and boolPtr build the options that make tests deterministic.
func levelPtr(level logging.Level) *logging.Level { return &level }
func boolPtr(value bool) *bool                    { return &value }

// testLogger builds a plain (colorless) logger at the requested level.
func testLogger(stdout, stderr *bytes.Buffer, level logging.Level) logging.Logger {
	return logging.NewWithOptions(stdout, stderr, logging.Options{
		Level:       levelPtr(level),
		StdoutColor: boolPtr(false),
		StderrColor: boolPtr(false),
	})
}

// TestLevelRouting covers the level-to-stream contract: Debug/Info on stdout,
// Warn/Error on stderr, and nothing on the other stream.
func TestLevelRouting(t *testing.T) {
	tests := []struct {
		name   string
		emit   func(logging.Logger)
		stream string
	}{
		{"debug to stdout", func(log logging.Logger) { log.Debug().Msg("debug record") }, "stdout"},
		{"info to stdout", func(log logging.Logger) { log.Info().Msg("info record") }, "stdout"},
		{"warn to stderr", func(log logging.Logger) { log.Warn().Msg("warn record") }, "stderr"},
		{"error to stderr", func(log logging.Logger) { log.Error().Msg("error record") }, "stderr"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			log := testLogger(&stdout, &stderr, logging.DebugLevel)

			tt.emit(log)

			want, other := stdout.String(), stderr.String()
			if tt.stream == "stderr" {
				want, other = stderr.String(), stdout.String()
			}
			if want == "" {
				t.Fatalf("%s is empty, want the record", tt.stream)
			}
			if other != "" {
				t.Errorf("record leaked to the other stream: %q", other)
			}
		})
	}
}

// TestNoDuplicateRecords covers acceptance: no record is written to both
// streams and no message is emitted twice.
func TestNoDuplicateRecords(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := testLogger(&stdout, &stderr, logging.DebugLevel)

	log.Debug().Msg("debug record")
	log.Info().Msg("info record")
	log.Warn().Msg("warn record")
	log.Error().Msg("error record")

	all := stdout.String() + stderr.String()
	for _, message := range []string{"debug record", "info record", "warn record", "error record"} {
		if got := strings.Count(all, message); got != 1 {
			t.Errorf("message %q appears %d times, want exactly 1", message, got)
		}
	}
}

// TestLevelFiltering covers level filtering: records below the configured
// level never reach either stream.
func TestLevelFiltering(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := testLogger(&stdout, &stderr, logging.WarnLevel)

	log.Debug().Msg("debug record")
	log.Info().Msg("info record")
	log.Warn().Msg("warn record")
	log.Error().Msg("error record")

	all := stdout.String() + stderr.String()
	if strings.Contains(all, "debug record") || strings.Contains(all, "info record") {
		t.Errorf("records below the configured level were emitted: %q", all)
	}
	if !strings.Contains(stderr.String(), "warn record") {
		t.Errorf("stderr = %q, want the warn record", stderr.String())
	}
	if !strings.Contains(stderr.String(), "error record") {
		t.Errorf("stderr = %q, want the error record", stderr.String())
	}
}

// TestDefaultLevelIsInfo covers the default logger: Debug is dropped and Info
// is emitted.
func TestDefaultLevelIsInfo(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := logging.NewWithOptions(&stdout, &stderr, logging.Options{
		StdoutColor: boolPtr(false),
		StderrColor: boolPtr(false),
	})

	log.Debug().Msg("debug record")
	log.Info().Msg("info record")

	if strings.Contains(stdout.String(), "debug record") {
		t.Errorf("default logger emitted a debug record: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "info record") {
		t.Errorf("stdout = %q, want the info record", stdout.String())
	}
}

// TestColorIsIndependentPerStream covers per-stream color decisions: one
// stream can emit ANSI escapes while the other stays plain.
func TestColorIsIndependentPerStream(t *testing.T) {
	tests := []struct {
		name      string
		stdoutCol bool
		stderrCol bool
	}{
		{"stdout color only", true, false},
		{"stderr color only", false, true},
	}

	const ansi = "\x1b["

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			log := logging.NewWithOptions(&stdout, &stderr, logging.Options{
				Level:       levelPtr(logging.DebugLevel),
				StdoutColor: boolPtr(tt.stdoutCol),
				StderrColor: boolPtr(tt.stderrCol),
			})

			log.Info().Msg("info record")
			log.Error().Msg("error record")

			if got := strings.Contains(stdout.String(), ansi); got != tt.stdoutCol {
				t.Errorf("stdout ANSI present = %v, want %v: %q", got, tt.stdoutCol, stdout.String())
			}
			if got := strings.Contains(stderr.String(), ansi); got != tt.stderrCol {
				t.Errorf("stderr ANSI present = %v, want %v: %q", got, tt.stderrCol, stderr.String())
			}
		})
	}
}

// TestNonTerminalOutputIsPlain covers redirected/piped output: buffers are not
// terminals, so the default logger never emits ANSI escapes.
func TestNonTerminalOutputIsPlain(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := logging.New(&stdout, &stderr)

	log.Info().Msg("info record")
	log.Error().Msg("error record")

	if strings.Contains(stdout.String()+stderr.String(), "\x1b[") {
		t.Errorf("non-terminal output contains ANSI escapes: %q / %q",
			stdout.String(), stderr.String())
	}
}

// TestConsoleFields covers structured fields on the human-readable line.
func TestConsoleFields(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := testLogger(&stdout, &stderr, logging.DebugLevel)

	log.Info().Str("filename", "db_id-00001_4.xml").Msg("Character extracted successfully")

	got := stdout.String()
	for _, want := range []string{"INF", "Character extracted successfully", "filename=db_id-00001_4.xml"} {
		if !strings.Contains(got, want) {
			t.Errorf("stdout = %q, want %q", got, want)
		}
	}
}

// TestConsoleArrayAndErrorFields covers the raw JSON array field, the
// conventional error field first, and quoting for values with spaces.
func TestConsoleArrayAndErrorFields(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := testLogger(&stdout, &stderr, logging.DebugLevel)

	log.Error().
		Str("path", "a b").
		Strs("files", []string{"a.xml", "b.xml"}).
		Err(errors.New("boom")).
		Msg("failed")

	got := stderr.String()
	for _, want := range []string{
		"ERR",
		"failed",
		`files=["a.xml","b.xml"]`,
		`path="a b"`,
		"error=boom",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	}
	if strings.Index(got, "error=") > strings.Index(got, "path=") {
		t.Errorf("stderr = %q, want error= before other fields", got)
	}
	if stdout.String() != "" {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}
