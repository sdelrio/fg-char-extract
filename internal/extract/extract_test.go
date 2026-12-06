package extract_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/extract"
)

func TestWriteCreatesPrivateFiles(t *testing.T) {
	dir := t.TempDir()
	target := extract.Target{
		Character: &character.Character{ID: "id-1"},
		Dir:       dir,
		Name:      "hero.xml",
	}

	if err := extract.Write([]extract.Target{target}); err != nil {
		t.Fatalf("Write() failed: %v", err)
	}

	path := filepath.Join(dir, "hero.xml")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	if !bytes.Contains(got, []byte("<character>")) {
		t.Errorf("output does not contain a character element: %q", got)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("statting output: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("file mode = %04o, want 0600", perm)
		}
	}
}

func TestWriteRejectsEscapingName(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "out")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("creating output directory: %v", err)
	}

	err := extract.Write([]extract.Target{{
		Character: &character.Character{ID: "id-1"},
		Dir:       dir,
		Name:      filepath.Join("..", "escape.xml"),
	}})
	if err == nil {
		t.Fatal("Write() succeeded for an escaping name")
	}
	if _, statErr := os.Stat(filepath.Join(parent, "escape.xml")); !os.IsNotExist(statErr) {
		t.Errorf("escape.xml exists outside the output directory: %v", statErr)
	}
}

func TestResolveDir(t *testing.T) {
	workDir := t.TempDir()
	otherDir := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("writing file: %v", err)
	}

	tests := []struct {
		name     string
		raw      string
		fallback string
		want     string
		wantErr  string
	}{
		{name: "empty uses fallback", fallback: workDir, want: workDir},
		{name: "requested directory wins over fallback", raw: workDir, fallback: otherDir, want: workDir},
		{name: "trims surrounding space", raw: "  " + workDir + "  ", fallback: otherDir, want: workDir},
		{name: "rejects a NUL byte", raw: "bad\x00dir", fallback: workDir, wantErr: "NUL"},
		{name: "rejects a missing directory", raw: missing, fallback: workDir, wantErr: "not an existing directory"},
		{name: "rejects a file", raw: file, fallback: workDir, wantErr: "not an existing directory"},
		{name: "requires some directory", wantErr: "Choose an output directory"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := extract.ResolveDir(tt.raw, tt.fallback)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ResolveDir(%q) error = %v, want containing %q", tt.raw, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveDir(%q) failed: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("ResolveDir(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
