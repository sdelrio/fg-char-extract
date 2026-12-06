package extract_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/extract"
)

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
