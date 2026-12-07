package character_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

const (
	fixturePath = "../../testdata/db.xml"
	goldenPath  = "../../testdata/expected_character_id-00001_4.xml"
)

// firstCharacter parses the fixture and returns its first character.
func firstCharacter(t *testing.T) *character.Character {
	t.Helper()

	var first *character.Character
	err := character.Parse(fixturePath, func(c *character.Character) error {
		if first == nil {
			first = c
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Parse(%q) failed: %v", fixturePath, err)
	}
	if first == nil {
		t.Fatalf("Parse(%q) returned no characters", fixturePath)
	}
	return first
}

func readGolden(t *testing.T) []byte {
	t.Helper()

	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}
	return want
}

func TestEncodeCharacterMatchesGolden(t *testing.T) {
	c := firstCharacter(t)

	var got bytes.Buffer
	if err := character.Encode(&got, c); err != nil {
		t.Fatalf("Encode() failed: %v", err)
	}

	want := readGolden(t)
	if !bytes.Equal(want, got.Bytes()) {
		t.Errorf("Encode() bytes do not match %s (want %d bytes, got %d)",
			goldenPath, len(want), got.Len())
	}
}

// twoCharacterGoldens maps the modern two-character fixture's entries, in
// document order, to their expected metadata and golden file (NFR-30).
var twoCharacterGoldens = []struct {
	id, name, level, golden string
}{
	{id: "id-00001", name: "Fistson", level: "4", golden: "../../testdata/expected_character_fistson_4.xml"},
	{id: "id-00002", name: "Healman", level: "4", golden: "../../testdata/expected_character_healman_4.xml"},
}

// TestTwoCharacterCampaignMatchesGoldens covers the modern FG release fixture:
// two top-level characters parsed in document order, each encoded against its
// own golden (NFR-30, A-43).
func TestTwoCharacterCampaignMatchesGoldens(t *testing.T) {
	const campaignPath = "../../testdata/db-2-chars.xml"

	var parsed []*character.Character
	err := character.Parse(campaignPath, func(c *character.Character) error {
		parsed = append(parsed, c)
		return nil
	})
	if err != nil {
		t.Fatalf("Parse(%q) failed: %v", campaignPath, err)
	}
	if len(parsed) != len(twoCharacterGoldens) {
		t.Fatalf("Parse(%q) returned %d characters, want %d",
			campaignPath, len(parsed), len(twoCharacterGoldens))
	}

	for i, want := range twoCharacterGoldens {
		c := parsed[i]
		if c.ID != want.id || c.Name != want.name || c.Level != want.level {
			t.Errorf("character %d = {ID: %q, Name: %q, Level: %q}, want {%q, %q, %q}",
				i, c.ID, c.Name, c.Level, want.id, want.name, want.level)
		}

		golden, err := os.ReadFile(want.golden)
		if err != nil {
			t.Fatalf("reading golden file %s: %v", want.golden, err)
		}
		if bytes.Contains(golden, []byte("\r")) {
			t.Errorf("%s contains CR bytes, want LF only", want.golden)
		}

		var got bytes.Buffer
		if err := character.Encode(&got, c); err != nil {
			t.Fatalf("Encode(%s) failed: %v", c.ID, err)
		}
		if !bytes.Equal(golden, got.Bytes()) {
			t.Errorf("Encode(%s) bytes do not match %s (want %d bytes, got %d)",
				c.ID, want.golden, len(golden), got.Len())
		}
	}
}

func TestSkillsMatchGoldenTotals(t *testing.T) {
	c := firstCharacter(t)

	want := []character.CharacterSkill{
		{Name: "Perception", Stat: "wisdom", Prof: 1, Total: 2},
		{Name: "Athletics", Stat: "strength", Prof: 1, Total: 5},
		{Name: "Intimidation", Stat: "charisma", Prof: 1, Total: 2},
		{Name: "Nature", Stat: "intelligence", Prof: 1, Total: 2},
		{Name: "Survival", Stat: "wisdom", Prof: 1, Total: 2},
	}
	if !reflect.DeepEqual(c.Skills, want) {
		t.Fatalf("Skills = %#v, want %#v", c.Skills, want)
	}

	// A-36/FR-35: the parser totals equal the encoder's <total> values.
	golden := string(readGolden(t))
	start := strings.Index(golden, "<skilllist>")
	end := strings.Index(golden, "</skilllist>")
	if start < 0 || end < start {
		t.Fatalf("golden file has no skilllist section")
	}
	block := golden[start:end]
	totalPattern := regexp.MustCompile(`<total type="number">(-?\d+)</total>`)
	matches := totalPattern.FindAllStringSubmatch(block, -1)
	if len(matches) != len(c.Skills) {
		t.Fatalf("golden skilllist has %d totals, parsed %d skills",
			len(matches), len(c.Skills))
	}
	for i, match := range matches {
		var total int
		if _, err := fmt.Sscanf(match[1], "%d", &total); err != nil {
			t.Fatalf("parsing golden total %q: %v", match[1], err)
		}
		if total != c.Skills[i].Total {
			t.Errorf("skill %q Total = %d, golden = %d",
				c.Skills[i].Name, c.Skills[i].Total, total)
		}
	}
}

func TestCharacterFilename(t *testing.T) {
	tests := []struct {
		name         string
		campaignBase string
		c            *character.Character
		want         string
	}{
		{
			name:         "default",
			campaignBase: "db",
			c:            &character.Character{ID: "id-00001", Level: "4"},
			want:         "db_id-00001_4.xml",
		},
		{
			name:         "trims level",
			campaignBase: "db",
			c:            &character.Character{ID: "id-00001", Level: " 4\n"},
			want:         "db_id-00001_4.xml",
		},
		{
			name:         "empty level",
			campaignBase: "db",
			c:            &character.Character{ID: "id-00001", Level: ""},
			want:         "db_id-00001_0.xml",
		},
		{
			name:         "whitespace level",
			campaignBase: "db",
			c:            &character.Character{ID: "id-00001", Level: " \t "},
			want:         "db_id-00001_0.xml",
		},
		{
			name:         "campaign base with spaces",
			campaignBase: "Curse of Strahd",
			c:            &character.Character{ID: "id-00001", Level: "4"},
			want:         "Curse of Strahd_id-00001_4.xml",
		},
		{
			name:         "campaign base with dots",
			campaignBase: "my.campaign",
			c:            &character.Character{ID: "id-00001", Level: "4"},
			want:         "my.campaign_id-00001_4.xml",
		},
		{
			name:         "blank campaign base falls back",
			campaignBase: "   ",
			c:            &character.Character{ID: "id-00001", Level: "4"},
			want:         "character_id-00001_4.xml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := character.Filename(tt.campaignBase, tt.c); got != tt.want {
				t.Errorf("Filename(%q, ...) = %q, want %q", tt.campaignBase, got, tt.want)
			}
		})
	}
}

func TestNormalizeFilename(t *testing.T) {
	c := &character.Character{ID: "id-1", Level: "4"}
	longOK := strings.Repeat("a", 251) + ".xml"
	longTooLong := strings.Repeat("a", 252) + ".xml"

	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty uses default", raw: "", want: "db_id-1_4.xml"},
		{name: "whitespace uses default", raw: "   ", want: "db_id-1_4.xml"},
		{name: "trims surrounding space", raw: "  Alice.xml  ", want: "Alice.xml"},
		{name: "adds xml extension", raw: "Alice", want: "Alice.xml"},
		{name: "keeps extension case", raw: "Alice.XML", want: "Alice.XML"},
		{name: "rejects parent traversal", raw: "../Alice.xml", wantErr: true},
		{name: "rejects slash", raw: "dir/Alice.xml", wantErr: true},
		{name: "rejects backslash", raw: `dir\Alice.xml`, wantErr: true},
		{name: "rejects nul", raw: "Alice\x00.xml", wantErr: true},
		{name: "rejects hidden", raw: ".Alice.xml", wantErr: true},
		{name: "rejects trailing dot", raw: "Alice.", wantErr: true},
		{name: "rejects other extension", raw: "Alice.txt", wantErr: true},
		{name: "rejects CON", raw: "CON", wantErr: true},
		{name: "rejects con.xml", raw: "con.xml", wantErr: true},
		{name: "rejects LPT9.xml", raw: "LPT9.xml", wantErr: true},
		{name: "accepts COM0.xml", raw: "COM0.xml", want: "COM0.xml"},
		{name: "accepts long name", raw: longOK, want: longOK},
		{name: "rejects oversized name", raw: longTooLong, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := character.NormalizeFilename(tt.raw, "db", c)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("NormalizeFilename(%q) = %q, want error", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeFilename(%q) failed: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("NormalizeFilename(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestFilenameFromPattern(t *testing.T) {
	c := &character.Character{ID: "id-1", Name: "Alice", Level: "4"}
	longOK := strings.Repeat("a", 251)
	longTooLong := strings.Repeat("a", 252)

	tests := []struct {
		name         string
		pattern      string
		campaignBase string
		c            *character.Character
		want         string
		wantErr      bool
	}{
		{name: "default tokens", pattern: "{campaign}_{id}_{level}", campaignBase: "db", c: c, want: "db_id-1_4.xml"},
		{name: "name and id", pattern: "{name}_{id}", campaignBase: "db", c: c, want: "Alice_id-1.xml"},
		{name: "literal text", pattern: "session-{name}", campaignBase: "db", c: c, want: "session-Alice.xml"},
		{name: "literal spaces", pattern: "my {name}", campaignBase: "db", c: c, want: "my Alice.xml"},
		{name: "empty name falls back to id", pattern: "{name}_{id}", campaignBase: "db",
			c: &character.Character{ID: "id-2", Level: "1"}, want: "id-2_id-2.xml"},
		{name: "trims name", pattern: "{name}", campaignBase: "db",
			c: &character.Character{ID: "id-2", Name: "  Bob  ", Level: "1"}, want: "Bob.xml"},
		{name: "empty level falls back to zero", pattern: "{id}_{level}", campaignBase: "db",
			c: &character.Character{ID: "id-2"}, want: "id-2_0.xml"},
		{name: "blank campaign falls back", pattern: "{campaign}", campaignBase: "  ",
			c: c, want: "character.xml"},
		{name: "campaign stem with spaces", pattern: "{campaign}_{id}", campaignBase: "Curse of Strahd",
			c: c, want: "Curse of Strahd_id-1.xml"},
		{name: "sanitizes forward slashes", pattern: "{name}", campaignBase: "db",
			c: &character.Character{ID: "id-2", Name: "A/B", Level: "1"}, want: "A-B.xml"},
		{name: "sanitizes backslashes", pattern: "{name}", campaignBase: "db",
			c: &character.Character{ID: "id-2", Name: `A\B`, Level: "1"}, want: "A-B.xml"},
		{name: "sanitizes control characters", pattern: "{name}", campaignBase: "db",
			c: &character.Character{ID: "id-2", Name: "A\tB\x00C", Level: "1"}, want: "A-B-C.xml"},
		{name: "rejects blank", pattern: "   ", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects unknown token", pattern: "{nope}", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects unclosed token", pattern: "{name", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects stray brace", pattern: "name}", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects slash", pattern: "a/b", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects backslash", pattern: `a\b`, campaignBase: "db", c: c, wantErr: true},
		{name: "rejects xml extension", pattern: "{name}.xml", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects uppercase xml", pattern: "{name}.XML", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects reserved name", pattern: "CON", campaignBase: "db", c: c, wantErr: true},
		{name: "rejects leading dot", pattern: ".{name}", campaignBase: "db", c: c, wantErr: true},
		{name: "accepts 255 bytes", pattern: longOK, campaignBase: "db", c: c,
			want: longOK + ".xml"},
		{name: "rejects oversized name", pattern: longTooLong, campaignBase: "db", c: c, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt := tt
			t.Parallel()
			got, err := character.FilenameFromPattern(tt.pattern, tt.campaignBase, tt.c)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("FilenameFromPattern(%q) = %q, want error", tt.pattern, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("FilenameFromPattern(%q) failed: %v", tt.pattern, err)
			}
			if got != tt.want {
				t.Errorf("FilenameFromPattern(%q) = %q, want %q", tt.pattern, got, tt.want)
			}
		})
	}
}

func TestWriteCharacterFile(t *testing.T) {
	c := firstCharacter(t)
	dir := t.TempDir()

	if err := character.WriteFile(dir, "custom.xml", c); err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "custom.xml"))
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	want := readGolden(t)
	if !bytes.Equal(want, got) {
		t.Errorf("written bytes do not match %s (want %d bytes, got %d)",
			goldenPath, len(want), len(got))
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "custom.xml"))
		if err != nil {
			t.Fatalf("statting output: %v", err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("file mode = %04o, want 0600", perm)
		}
	}
}

func TestWriteCharacterRejectsEscapingNames(t *testing.T) {
	c := firstCharacter(t)
	parent := t.TempDir()
	dir := filepath.Join(parent, "out")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("creating output directory: %v", err)
	}

	names := []string{
		filepath.Join("..", "escape.xml"),
		filepath.Join(dir, "absolute.xml"),
	}
	for _, name := range names {
		if err := character.WriteFile(dir, name, c); err == nil {
			t.Errorf("WriteFile(%q) succeeded, want an error", name)
		}
	}

	if _, err := os.Stat(filepath.Join(parent, "escape.xml")); !os.IsNotExist(err) {
		t.Errorf("escape.xml exists outside the output directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "absolute.xml")); !os.IsNotExist(err) {
		t.Errorf("absolute.xml was written: %v", err)
	}
}

func TestWriteCharacterUsesDefaultFilename(t *testing.T) {
	c := firstCharacter(t)
	want := readGolden(t)

	dir := t.TempDir()
	t.Chdir(dir)

	if err := character.WriteToWorkingDir("db", c); err != nil {
		t.Fatalf("WriteToWorkingDir() failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, "db_id-00001_4.xml"))
	if err != nil {
		t.Fatalf("reading default output: %v", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("written bytes do not match %s (want %d bytes, got %d)",
			goldenPath, len(want), len(got))
	}
}
