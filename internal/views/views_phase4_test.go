package views

import (
	"strings"
	"testing"
)

func TestCharacterListRendersExtractionFields(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{
		{
			ID:             "id-1",
			Name:           "Alice",
			Level:          "3",
			Selected:       true,
			Filename:       "alice.xml",
			Dir:            "/tmp/out",
			SaveDialogHref: "/save-dialog?dir=%2Ftmp%2Fout&id=id-1&name=alice.xml",
		},
	}, ""))

	for _, want := range []string{
		`name="id"`,
		`value="id-1"`,
		"checked",
		`name="file_id-1"`,
		`value="alice.xml"`,
		`name="dir_id-1"`,
		`value="/tmp/out"`,
		`data-character-row="id-1"`,
		`data-save-dialog="id-1"`,
		`hx-target="#save-dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("character list missing %q", want)
		}
	}
}

func TestExtractResultEscapesUserData(t *testing.T) {
	body := render(t, ExtractResult(ExtractResultData{
		Count: 1,
		Files: []ExtractFile{{
			Dir:  `/tmp/<campaign>`,
			Name: `a&b.xml`,
		}},
	}))

	for _, want := range []string{
		"1 character",
		`/tmp/&lt;campaign&gt;`,
		`a&amp;b.xml`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("extract result missing escaped %q", want)
		}
	}
	if strings.Contains(body, "<campaign>") {
		t.Error("extract result renders user data as live markup")
	}
}

func TestExtractResultRendersError(t *testing.T) {
	body := render(t, ExtractResult(ExtractResultData{Error: "Select at least one character."}))

	if !strings.Contains(body, "Select at least one character.") {
		t.Error("extract result missing error message")
	}
	if strings.Contains(body, "Extracted") {
		t.Error("error result renders a success heading")
	}
}

func TestSaveDialogRendersPicker(t *testing.T) {
	body := render(t, SaveDialog(SaveDialogData{
		ID:            "id-1",
		CharacterName: "Alice",
		Filename:      "alice.xml",
		Dir:           "/tmp/campaigns",
		ParentHref:    "/save-dialog?dir=%2Ftmp&id=id-1&name=alice.xml",
		Dirs: []BrowseEntry{
			{Name: "sheets", Path: "/tmp/campaigns/sheets", Href: "/save-dialog?dir=%2Ftmp%2Fcampaigns%2Fsheets&id=id-1&name=alice.xml"},
		},
	}))

	for _, want := range []string{
		"Save Alice",
		`data-character-id="id-1"`,
		`data-dir="/tmp/campaigns"`,
		`name="filename"`,
		`value="alice.xml"`,
		"sheets/",
		"Use this location",
		"Cancel",
		`hx-target="#save-dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("save dialog missing %q", want)
		}
	}
}
