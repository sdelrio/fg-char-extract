package character_test

import (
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
