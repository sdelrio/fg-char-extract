package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const (
	fixturePath = "tests/db.xml"
	goldenPath  = "tests/expected_character_id-00001_4.xml"
)

// firstCharacter parses the fixture and returns its first character.
func firstCharacter(t *testing.T) *Character {
	t.Helper()

	var first *Character
	err := parse(fixturePath, func(c *Character) error {
		if first == nil {
			first = c
		}
		return nil
	})
	if err != nil {
		t.Fatalf("parse(%q) failed: %v", fixturePath, err)
	}
	if first == nil {
		t.Fatalf("parse(%q) returned no characters", fixturePath)
	}
	return first
}

func TestEncodeCharacterMatchesGolden(t *testing.T) {
	c := firstCharacter(t)

	var got bytes.Buffer
	if err := encodeCharacter(&got, c); err != nil {
		t.Fatalf("encodeCharacter() failed: %v", err)
	}

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}
	if !bytes.Equal(want, got.Bytes()) {
		t.Errorf("encodeCharacter() bytes do not match %s (want %d bytes, got %d)",
			goldenPath, len(want), got.Len())
	}
}

func TestCharacterFilename(t *testing.T) {
	tests := []struct {
		name string
		c    *Character
		want string
	}{
		{
			name: "default",
			c:    &Character{ID: "id-00001", Level: "4"},
			want: "character_id-00001_4.xml",
		},
		{
			name: "trims level",
			c:    &Character{ID: "id-00001", Level: " 4\n"},
			want: "character_id-00001_4.xml",
		},
		{
			name: "empty level",
			c:    &Character{ID: "id-00001", Level: ""},
			want: "character_id-00001_0.xml",
		},
		{
			name: "whitespace level",
			c:    &Character{ID: "id-00001", Level: " \t "},
			want: "character_id-00001_0.xml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := characterFilename(tt.c); got != tt.want {
				t.Errorf("characterFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWriteCharacterFile(t *testing.T) {
	c := firstCharacter(t)
	dir := t.TempDir()

	if err := writeCharacterFile(dir, "custom.xml", c); err != nil {
		t.Fatalf("writeCharacterFile() failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "custom.xml"))
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("written bytes do not match %s (want %d bytes, got %d)",
			goldenPath, len(want), len(got))
	}
}

func TestWriteCharacterUsesDefaultFilename(t *testing.T) {
	c := firstCharacter(t)
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}

	dir := t.TempDir()
	t.Chdir(dir)

	if err := writeCharacter(c); err != nil {
		t.Fatalf("writeCharacter() failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "character_id-00001_4.xml"))
	if err != nil {
		t.Fatalf("reading default output: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("written bytes do not match %s (want %d bytes, got %d)",
			goldenPath, len(want), len(got))
	}
}
