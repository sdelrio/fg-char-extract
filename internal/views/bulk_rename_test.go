package views

import (
	"strings"
	"testing"
)

func TestBulkRenameDialog(t *testing.T) {
	body := render(t, BulkRenameDialog(BulkRenameData{
		DefaultPattern: DefaultBulkPattern,
		CampaignStem:   "db",
	}))

	for _, want := range []string{
		`data-bulk-rename-content`,
		`data-bulk-rename-form`,
		`method="post"`,
		`action="/filenames"`,
		`data-campaign-stem="db"`,
		`id="bulk-rename-title"`,
		"Rename selected characters",
		`data-bulk-scope`,
		"Applies to 0 selected characters",
		`for="bulk-pattern"`,
		"Filename pattern",
		`name="pattern"`,
		`value="{campaign}_{id}_{level}"`,
		`data-bulk-pattern`,
		`<code>{name}</code>`,
		`<code>{id}</code>`,
		`<code>{level}</code>`,
		`<code>{campaign}</code>`,
		".xml is appended automatically",
		"Alice_id-00001.xml",
		`aria-live="polite"`,
		`data-bulk-preview`,
		`role="alert"`,
		`data-bulk-error`,
		`data-bulk-cancel`,
		`data-bulk-apply`,
		"disabled",
		`data-bulk-form-state`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("bulk rename dialog missing %q: %s", want, body)
		}
	}
	for _, unwanted := range []string{"<html", "<!DOCTYPE"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("bulk rename dialog contains full-page markup %q", unwanted)
		}
	}
}

func TestBulkRenameDialogEscapesPattern(t *testing.T) {
	body := render(t, BulkRenameDialog(BulkRenameData{
		DefaultPattern: DefaultBulkPattern,
		CampaignStem:   "db",
		Pattern:        `{name}<script>&`,
	}))

	if strings.Contains(body, "<script>&") {
		t.Errorf("pattern was not escaped: %s", body)
	}
	if !strings.Contains(body, `value="{name}&lt;script&gt;&amp;"`) {
		t.Errorf("escaped pattern missing: %s", body)
	}
}

func TestBulkRenameDialogUsesPostedPattern(t *testing.T) {
	body := render(t, BulkRenameDialog(BulkRenameData{
		DefaultPattern: DefaultBulkPattern,
		CampaignStem:   "db",
		Pattern:        "{name}_{id}",
	}))

	if !strings.Contains(body, `value="{name}_{id}"`) {
		t.Errorf("posted pattern missing: %s", body)
	}
}

func TestLibraryShowsBulkRename(t *testing.T) {
	body := render(t, Library(LibraryData{
		CampaignStem: "db",
		Characters: []CharacterItem{
			{ID: "id-a", Name: "Alice", Level: "3", Filename: "db_id-a_3.xml"},
			{ID: "id-b", Name: "Bob", Level: "5", Filename: "db_id-b_5.xml"},
		},
		ZipFilename: "db-characters.zip",
	}))

	for _, want := range []string{
		`data-bulk-rename`,
		`aria-haspopup="dialog"`,
		">Bulk rename…</button>",
		`id="bulk-rename-dialog"`,
		`class="fgce-dialog"`,
		`aria-labelledby="bulk-rename-title"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("library page missing %q: %s", want, body)
		}
	}
}
