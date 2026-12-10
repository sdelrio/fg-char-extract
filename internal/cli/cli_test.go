package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/cli"
	"github.com/sdelrio/fg-char-extract/internal/logging"
	"github.com/sdelrio/fg-char-extract/internal/server"
)

const (
	fixturePath = "../../testdata/db.xml"
	goldenPath  = "../../testdata/expected_character_id-00001_4.xml"
)

// TestRun is the CLI regression (A-1): the default mode writes the golden
// bytes into the working directory and exits 0.
func TestRun(t *testing.T) {
	fixture, err := filepath.Abs(fixturePath)
	if err != nil {
		t.Fatalf("filepath.Abs() failed: %v", err)
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}

	// The CLI writes to the working directory, so run it from a scratch one.
	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer
	if code := cli.New("dev").Run([]string{fixture}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() = %d, want 0; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Character extracted successfully") {
		t.Errorf("stdout = %q, want the extraction log on stdout", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	got, err := os.ReadFile("db_id-00001_4.xml")
	if err != nil {
		t.Fatalf("reading generated file: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("generated content does not match %s (want %d bytes, got %d)",
			goldenPath, len(want), len(got))
	}
}

// TestRunUsesCampaignBasename covers A-1: the default output name uses the
// campaign file's stem, preserving case and spaces.
func TestRunUsesCampaignBasename(t *testing.T) {
	fixture, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	campaign := filepath.Join(t.TempDir(), "Campaigns", "Curse of Strahd.xml")
	if err := os.MkdirAll(filepath.Dir(campaign), 0o755); err != nil {
		t.Fatalf("creating campaign directory: %v", err)
	}
	if err := os.WriteFile(campaign, fixture, 0o644); err != nil {
		t.Fatalf("writing campaign: %v", err)
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}

	t.Chdir(t.TempDir())

	var stdout, stderr bytes.Buffer
	if code := cli.New("dev").Run([]string{campaign}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() = %d, want 0; stderr: %s", code, stderr.String())
	}

	got, err := os.ReadFile("Curse of Strahd_id-00001_4.xml")
	if err != nil {
		t.Fatalf("reading generated file: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("generated content does not match %s (want %d bytes, got %d)",
			goldenPath, len(want), len(got))
	}
}

func TestRunExtractUsesDefaultFilename(t *testing.T) {
	var got string
	c := cli.New("dev")
	c.Extract = func(filename string, _ logging.Logger) error {
		got = filename
		return nil
	}

	var stdout, stderr bytes.Buffer
	if code := c.Run(nil, &stdout, &stderr); code != 0 {
		t.Fatalf("Run() = %d, want 0", code)
	}
	if got != "db.xml" {
		t.Errorf("extracted %q, want the default db.xml", got)
	}
}

func TestRunExtractFailureExitsOne(t *testing.T) {
	c := cli.New("dev")
	c.Extract = func(string, logging.Logger) error { return errors.New("boom") }

	var stdout, stderr bytes.Buffer
	if code := c.Run([]string{"campaign.xml"}, &stdout, &stderr); code != 1 {
		t.Fatalf("Run() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Execution failed") {
		t.Errorf("stderr = %q, want the failure log", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

// writeRejectedCampaign writes body to a file outside the working directory,
// so a rejected run can prove the working directory stays empty.
func writeRejectedCampaign(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "input.xml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("writing invalid campaign: %v", err)
	}
	return path
}

// absPath resolves a fixture path before the test changes directory.
func absPath(t *testing.T, path string) string {
	t.Helper()

	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", path, err)
	}
	return abs
}

// TestRunRejectsInvalidCampaign covers FR-42/NFR-33: the CLI validates the
// whole campaign before writing, exits 1 with the reason on stderr, and leaves
// the working directory empty.
func TestRunRejectsInvalidCampaign(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "wrong document element",
			path: writeRejectedCampaign(t, `<!DOCTYPE html><html><body>not a campaign</body></html>`),
			want: "not a Fantasy Grounds campaign database",
		},
		{
			name: "missing character section",
			path: writeRejectedCampaign(t, `<root><character><id-1/></character></root>`),
			want: "no <charsheet> or <charsheets> section",
		},
		{
			name: "empty campaign",
			path: writeRejectedCampaign(t, `<root><charsheet><public><id-1/></public></charsheet></root>`),
			want: "campaign has no characters",
		},
		{
			name: "single-character export",
			path: absPath(t, "../../testdata/reference/db-2-chars-fistson-raw.xml"),
			want: "not a Fantasy Grounds campaign database",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workDir := t.TempDir()
			t.Chdir(workDir)

			var stdout, stderr bytes.Buffer
			code := cli.New("dev").Run([]string{tt.path}, &stdout, &stderr)

			if code != 1 {
				t.Fatalf("Run() = %d, want 1; stderr: %s", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "Execution failed") {
				t.Errorf("stderr = %q, want the failure log", stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.want) {
				t.Errorf("stderr = %q, want the reason %q", stderr.String(), tt.want)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			entries, err := os.ReadDir(workDir)
			if err != nil {
				t.Fatalf("reading working directory: %v", err)
			}
			if len(entries) != 0 {
				t.Errorf("wrote %d files for an invalid campaign", len(entries))
			}
		})
	}
}

// TestRunRejectsDuplicateIDs proves the CLI now validates the campaign the same
// way the server does, so duplicate IDs fail before the first write.
func TestRunRejectsDuplicateIDs(t *testing.T) {
	path := writeRejectedCampaign(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name></id-1>
		<id-1><name>Bob</name></id-1>
	</charsheet></root>`)
	workDir := t.TempDir()
	t.Chdir(workDir)

	var stdout, stderr bytes.Buffer
	code := cli.New("dev").Run([]string{path}, &stdout, &stderr)

	if code != 1 {
		t.Fatalf("Run() = %d, want 1; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "duplicate character ID") {
		t.Errorf("stderr = %q, want the duplicate ID reason", stderr.String())
	}
	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatalf("reading working directory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("wrote %d files for a duplicate-ID campaign", len(entries))
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.New("v1.2.3").Run([]string{"--version"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("Run() = %d, want 0", code)
	}
	if want := "fg-char-extract version v1.2.3\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunVersionStripsReleaseTag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.New("fg-char-extract-v0.3.0").Run([]string{"--version"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("Run() = %d, want 0", code)
	}
	if want := "fg-char-extract version v0.3.0\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunVersionWinsOverUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.New("v1.2.3").Run([]string{"-v", "--addr", "127.0.0.1:9090"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("Run() = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "fg-char-extract version") {
		t.Errorf("stdout = %q, want version line", stdout.String())
	}
}

func TestRunVersionSkipsExtraction(t *testing.T) {
	c := cli.New("v1.2.3")
	c.Extract = func(string, logging.Logger) error {
		t.Error("--version must not read input")
		return nil
	}

	var stdout, stderr bytes.Buffer
	if code := c.Run([]string{"--version", "campaign.xml"}, &stdout, &stderr); code != 0 {
		t.Errorf("Run() = %d, want 0", code)
	}
}

func TestRunUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.New("dev").Run([]string{"--addr", "127.0.0.1:9090"}, &stdout, &stderr)

	if code != 2 {
		t.Errorf("Run() = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "--addr requires --serve") {
		t.Errorf("stderr = %q, want --addr guidance", stderr.String())
	}
	if !strings.Contains(stderr.String(), "Usage:") {
		t.Errorf("stderr = %q, want usage text", stderr.String())
	}
}

func TestRunHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.New("dev").Run([]string{"--help"}, &stdout, &stderr)

	if code != 0 {
		t.Errorf("Run() = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("stdout = %q, want usage text", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunServe(t *testing.T) {
	tests := []struct {
		name    string
		version string
		args    []string
		want    server.Config
	}{
		{
			name:    "with a campaign file",
			version: "v1.2.3",
			args:    []string{"--serve", "--addr", "127.0.0.1:0", "campaign.xml"},
			want: server.Config{
				Addr:         "127.0.0.1:0",
				CampaignFile: "campaign.xml",
				Version:      "v1.2.3",
			},
		},
		{
			name:    "without a campaign file",
			version: "v1.2.3",
			args:    []string{"--serve"},
			want:    server.Config{Version: "v1.2.3"},
		},
		{
			name:    "dev build selects the dev cache policy",
			version: "dev",
			args:    []string{"--serve"},
			want:    server.Config{Dev: true, Version: "dev"},
		},
		{
			name:    "release tag is displayed short",
			version: "fg-char-extract-v1.2.3",
			args:    []string{"--serve"},
			want:    server.Config{Version: "v1.2.3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := cli.New(tt.version)
			var got server.Config
			var calls int
			c.Serve = func(ctx context.Context, cfg server.Config) error {
				if ctx == nil {
					t.Error("Serve was called without a context")
				}
				calls++
				got = cfg
				return nil
			}
			c.Extract = func(string, logging.Logger) error {
				t.Error("--serve must not run CLI extraction")
				return nil
			}

			var stdout, stderr bytes.Buffer
			if code := c.Run(tt.args, &stdout, &stderr); code != 0 {
				t.Fatalf("Run() = %d, want 0; stderr: %s", code, stderr.String())
			}
			if calls != 1 {
				t.Fatalf("Serve was called %d times, want 1", calls)
			}
			if got.Addr != tt.want.Addr ||
				got.CampaignFile != tt.want.CampaignFile ||
				got.Dev != tt.want.Dev ||
				got.Version != tt.want.Version {
				t.Errorf("Serve config = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRunServeFailureExitsOne(t *testing.T) {
	c := cli.New("dev")
	c.Serve = func(context.Context, server.Config) error { return errors.New("boom") }

	var stdout, stderr bytes.Buffer
	if code := c.Run([]string{"--serve"}, &stdout, &stderr); code != 1 {
		t.Fatalf("Run() = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "Server failed") {
		t.Errorf("stderr = %q, want the failure log", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}
