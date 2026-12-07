package server_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/server"
)

func TestBulkRenameSelected(t *testing.T) {
	outDir := t.TempDir()
	dirA := t.TempDir()
	dirB := t.TempDir()
	s := loadedServer(t, twoCharacterFixture(t))

	rec := postForm(t, s, "/filenames", url.Values{
		"id":        {"id-a"},
		"pattern":   {"{name}_{id}"},
		"preview":   {"id-b"},
		"out":       {outDir},
		"file_id-a": {"edited.xml"},
		"file_id-b": {"keep.xml"},
		"dir_id-a":  {dirA},
		"dir_id-b":  {dirB},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`value="Alice_id-a.xml"`,
		`value="keep.xml"`,
		`value="` + outDir + `"`,
		`value="` + dirA + `"`,
		`value="` + dirB + `"`,
		`id="detail-title"`,
		">Bob<",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("renamed library missing %q", want)
		}
	}
	if got := strings.Count(body, "checked"); got != 1 {
		t.Errorf("renamed library has %d checked boxes, want 1", got)
	}
	if strings.Contains(body, "Extracted 1 character") {
		t.Error("bulk rename reported an extraction")
	}
	if entries, err := os.ReadDir(outDir); err != nil || len(entries) != 0 {
		t.Errorf("bulk rename wrote to the output directory: %v (%v)", entries, err)
	}
}

func TestBulkRenameNoSelection(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	rec := postForm(t, s, "/filenames", url.Values{
		"pattern": {"{name}"},
		"out":     {t.TempDir()},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Select at least one character",
		"db_id-a_3.xml",
		"db_id-b_5.xml",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("no-selection response missing %q", want)
		}
	}
}

func TestBulkRenameInvalid(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
	}{
		{name: "unknown token", pattern: "{nope}"},
		{name: "slash", pattern: "a/b"},
		{name: "backslash", pattern: `a\b`},
		{name: "extension", pattern: "{name}.xml"},
		{name: "blank", pattern: "   "},
		{name: "reserved", pattern: "CON"},
		{name: "oversized", pattern: strings.Repeat("a", 252)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outDir := t.TempDir()
			s := loadedServer(t, twoCharacterFixture(t))

			rec := postForm(t, s, "/filenames", url.Values{
				"id":      {"id-a"},
				"pattern": {tt.pattern},
				"out":     {outDir},
			})

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s",
					rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range []string{
				`role="alert"`,
				"Alice:",
				"db_id-a_3.xml",
				"db_id-b_5.xml",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("invalid-pattern response missing %q", want)
				}
			}
			if entries, err := os.ReadDir(outDir); err != nil || len(entries) != 0 {
				t.Errorf("invalid pattern wrote files: %v (%v)", entries, err)
			}
		})
	}
}

func TestBulkRenameSanitizesName(t *testing.T) {
	fixture := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-x><name>A/B\C</name><level>2</level></id-x>
		<id-y><level>1</level></id-y>
	</charsheet></root>`)
	s := loadedServer(t, fixture)

	rec := postForm(t, s, "/filenames", url.Values{
		"id":      {"id-x", "id-y"},
		"pattern": {"{campaign}_{name}"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`value="db_A-B-C.xml"`,
		`value="db_id-y.xml"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("sanitized rename missing %q", want)
		}
	}
}

func TestBulkRenameUnknownID(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	rec := postForm(t, s, "/filenames", url.Values{
		"id":      {"missing"},
		"pattern": {"{name}"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not in the loaded campaign") {
		t.Error("unknown ID did not explain the failure")
	}
}

func TestBulkRenameWithoutCampaign(t *testing.T) {
	rec := postForm(t, server.New(server.Config{}), "/filenames", url.Values{
		"pattern": {"{name}"},
	})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// Ensure the new route cannot create or modify files even with a complete
// output-directory selection.
func TestBulkRenameWritesNothing(t *testing.T) {
	outDir := t.TempDir()
	s := loadedServer(t, twoCharacterFixture(t))

	rec := postForm(t, s, "/filenames", url.Values{
		"id":      {"id-a", "id-b"},
		"pattern": {"{campaign}_{id}"},
		"out":     {outDir},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if entries, err := os.ReadDir(outDir); err != nil || len(entries) != 0 {
		t.Errorf("bulk rename wrote files: %v (%v)", entries, err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "db_id-a_3.xml")); !os.IsNotExist(err) {
		t.Errorf("bulk rename created db_id-a_3.xml")
	}
}
