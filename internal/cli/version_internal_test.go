package cli

import "testing"

// TestNormalizeVersion covers the release display rule: the component prefix is
// stripped so users see vX.Y.Z, while dev and already-short values survive.
func TestNormalizeVersion(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"development build", "dev", "dev"},
		{"empty", "", ""},
		{"release tag", "fg-char-extract-v0.3.0", "v0.3.0"},
		{"release tag with prerelease", "fg-char-extract-v0.4.0-rc.1", "v0.4.0-rc.1"},
		{"short version", "v0.3.0", "v0.3.0"},
		{"prerelease only", "v9.9.9-e2e", "v9.9.9-e2e"},
		{"bare semver", "0.3.0", "0.3.0"},
		{"component without a version", "fg-char-extract-dev", "fg-char-extract-dev"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeVersion(tt.input); got != tt.want {
				t.Errorf("normalizeVersion(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
