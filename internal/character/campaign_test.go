package character_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

func TestLoadCampaign(t *testing.T) {
	campaign, err := character.LoadCampaign(fixturePath)
	if err != nil {
		t.Fatalf("LoadCampaign() failed: %v", err)
	}

	abs, err := filepath.Abs(fixturePath)
	if err != nil {
		t.Fatalf("filepath.Abs() failed: %v", err)
	}
	if campaign.Path != abs {
		t.Errorf("Path = %q, want absolute %q", campaign.Path, abs)
	}
	if len(campaign.Characters) != 1 {
		t.Fatalf("len(Characters) = %d, want 1", len(campaign.Characters))
	}
	if got := campaign.Characters[0].ID; got != "id-00001" {
		t.Errorf("Characters[0].ID = %q, want id-00001", got)
	}
}

func TestLoadCampaignDuplicateID(t *testing.T) {
	path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name></id-1>
		<id-1><name>Bob</name></id-1>
	</charsheet></root>`)

	_, err := character.LoadCampaign(path)
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("LoadCampaign() error = %v, want duplicate ID error", err)
	}
}

func TestLoadCampaignMissingFile(t *testing.T) {
	_, err := character.LoadCampaign(filepath.Join(t.TempDir(), "missing.xml"))
	if err == nil {
		t.Fatal("LoadCampaign() succeeded for a missing file")
	}
}

// TestLoadCampaignRejectsNonCampaign covers the structural identity rules: the
// document element must be <root> and a character section must exist.
func TestLoadCampaignRejectsNonCampaign(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "html document",
			body: `<!DOCTYPE html><html><body>not a campaign</body></html>`,
			want: "document element is <html>, want <root>",
		},
		{
			name: "arbitrary xml",
			body: `<?xml version="1.0"?><note><body/></note>`,
			want: "document element is <note>, want <root>",
		},
		{
			name: "empty file",
			body: "",
			want: "no document element",
		},
		{
			name: "whitespace and comments only",
			body: "  \n<!-- nothing here -->\n",
			want: "no document element",
		},
		{
			name: "root without a character section",
			body: `<root><foo/></root>`,
			want: "no <charsheet> or <charsheets> section",
		},
		{
			name: "uppercase root is not accepted",
			body: `<ROOT><charsheet><id-1><name>Alice</name></id-1></charsheet></ROOT>`,
			want: "document element is <ROOT>, want <root>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFixture(t, tt.body)

			campaign, err := character.LoadCampaign(path)
			if err == nil {
				t.Fatalf("LoadCampaign() loaded %d characters, want an error", len(campaign.Characters))
			}
			if !errors.Is(err, character.ErrNotCampaign) {
				t.Errorf("LoadCampaign() error = %v, want ErrNotCampaign", err)
			}
			if errors.Is(err, character.ErrEmptyCampaign) {
				t.Errorf("LoadCampaign() error = %v, also matches ErrEmptyCampaign", err)
			}
			if !strings.Contains(err.Error(), "loading campaign ") {
				t.Errorf("error %q does not name the campaign path", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not name the reason %q", err, tt.want)
			}
		})
	}
}

// TestLoadCampaignRejectsCharacterExport proves the raw FG single-character
// exports are not treated as empty campaigns: they have <root> but no
// <charsheet>/<charsheets> section.
func TestLoadCampaignRejectsCharacterExport(t *testing.T) {
	_, err := character.LoadCampaign("../../testdata/reference/db-2-chars-fistson-raw.xml")

	if !errors.Is(err, character.ErrNotCampaign) {
		t.Fatalf("LoadCampaign() error = %v, want ErrNotCampaign", err)
	}
	if !strings.Contains(err.Error(), "no <charsheet> or <charsheets> section") {
		t.Errorf("error %q does not explain the missing section", err)
	}
}

// TestLoadCampaignRejectsEmptyCampaign covers sections that exist but have no
// parsable character entries.
func TestLoadCampaignRejectsEmptyCampaign(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty charsheet", body: `<root><charsheet/></root>`},
		{name: "empty charsheets", body: `<root><charsheets/></root>`},
		{name: "public only", body: `<root><charsheet><public><id-1/></public></charsheet></root>`},
		{name: "holder only", body: `<root><charsheets><holder1><id-1/></holder1></charsheets></root>`},
		{name: "whitespace only", body: "<root><charsheet> \n\t </charsheet></root>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFixture(t, tt.body)

			campaign, err := character.LoadCampaign(path)
			if err == nil {
				t.Fatalf("LoadCampaign() loaded %d characters, want an error", len(campaign.Characters))
			}
			if !errors.Is(err, character.ErrEmptyCampaign) {
				t.Errorf("LoadCampaign() error = %v, want ErrEmptyCampaign", err)
			}
			if errors.Is(err, character.ErrNotCampaign) {
				t.Errorf("LoadCampaign() error = %v, also matches ErrNotCampaign", err)
			}
			if !strings.Contains(err.Error(), "the <charsheet> section is empty") {
				t.Errorf("error %q does not explain the empty section", err)
			}
		})
	}
}

func TestLoadCampaignAcceptsMinimalCampaign(t *testing.T) {
	path := writeFixture(t, `<root><charsheet><id-1><name>Alice</name><level>3</level></id-1></charsheet></root>`)

	campaign, err := character.LoadCampaign(path)
	if err != nil {
		t.Fatalf("LoadCampaign() failed: %v", err)
	}
	if len(campaign.Characters) != 1 {
		t.Fatalf("len(Characters) = %d, want 1", len(campaign.Characters))
	}
	if got := campaign.Characters[0]; got.ID != "id-1" || got.Name != "Alice" || got.Level != "3" {
		t.Errorf("Characters[0] = %+v, want id-1/Alice/3", got)
	}
}

// TestLoadCampaignAcceptsNamespacedRoot proves the document element is compared
// on Name.Local, so a namespace does not hide <root>.
func TestLoadCampaignAcceptsNamespacedRoot(t *testing.T) {
	path := writeFixture(t, `<root xmlns="urn:fantasy-grounds"><charsheet><id-1><name>Alice</name></id-1></charsheet></root>`)

	campaign, err := character.LoadCampaign(path)
	if err != nil {
		t.Fatalf("LoadCampaign() failed: %v", err)
	}
	if len(campaign.Characters) != 1 || campaign.Characters[0].ID != "id-1" {
		t.Errorf("Characters = %+v, want one id-1", campaign.Characters)
	}
}

// TestLoadCampaignMalformedIsNotNotCampaign keeps corrupt files distinct from
// wrong files: the decoder error must not be misclassified.
func TestLoadCampaignMalformedIsNotNotCampaign(t *testing.T) {
	path := writeFixture(t, `<root><charsheet><id-1><name>Alice</name>`)

	_, err := character.LoadCampaign(path)
	if err == nil {
		t.Fatal("LoadCampaign() succeeded for malformed XML")
	}
	if errors.Is(err, character.ErrNotCampaign) || errors.Is(err, character.ErrEmptyCampaign) {
		t.Errorf("LoadCampaign() error = %v, want a decoder error, not a campaign identity error", err)
	}
	if !strings.Contains(err.Error(), "decoding token") {
		t.Errorf("error %q does not keep the decoder reason", err)
	}
}

func TestCampaignStem(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "plain basename", path: "/campaigns/db.xml", want: "db"},
		{name: "spaces and case", path: "/campaigns/Curse of Strahd.xml", want: "Curse of Strahd"},
		{name: "multiple dots", path: "/campaigns/my.campaign.xml", want: "my.campaign"},
		{name: "no extension", path: "/campaigns/db", want: "db"},
		{name: "uppercase extension", path: "/campaigns/Db.XML", want: "Db"},
		{name: "dotfile has no stem", path: "/campaigns/.xml", want: ""},
		{name: "empty path", path: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := character.CampaignStem(tt.path); got != tt.want {
				t.Errorf("CampaignStem(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestCampaignByID(t *testing.T) {
	campaign := &character.Campaign{
		Characters: []character.Character{{ID: "id-1"}, {ID: "id-2"}},
	}

	tests := []struct {
		name string
		id   string
		want string
	}{
		{name: "first", id: "id-1", want: "id-1"},
		{name: "last", id: "id-2", want: "id-2"},
		{name: "unknown", id: "missing", want: ""},
		{name: "empty", id: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := campaign.ByID(tt.id)
			if tt.want == "" {
				if got != nil {
					t.Fatalf("ByID(%q) = %v, want nil", tt.id, got)
				}
				return
			}
			if got == nil || got.ID != tt.want {
				t.Errorf("ByID(%q) = %v, want %q", tt.id, got, tt.want)
			}
		})
	}
}
