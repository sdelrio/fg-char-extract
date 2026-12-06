package main

import (
	"archive/zip"
	"bytes"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// twoCharacterFixture writes a campaign with two characters in document order.
func twoCharacterFixture(t *testing.T) string {
	t.Helper()

	return writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-a><name>Alice</name><level>3</level></id-a>
		<id-b><name>Bob</name><level>5</level></id-b>
	</charsheet></root>`)
}

// fixtureCharacterBytes returns the CLI bytes for every character in a fixture.
func fixtureCharacterBytes(t *testing.T, fixture string) map[string][]byte {
	t.Helper()

	campaign, err := loadCampaign(fixture)
	if err != nil {
		t.Fatalf("loadCampaign(%q) failed: %v", fixture, err)
	}

	out := make(map[string][]byte, len(campaign.Characters))
	for i := range campaign.Characters {
		var buf bytes.Buffer
		if err := encodeCharacter(&buf, &campaign.Characters[i]); err != nil {
			t.Fatalf("encodeCharacter(%q) failed: %v", campaign.Characters[i].ID, err)
		}
		out[campaign.Characters[i].ID] = buf.Bytes()
	}
	return out
}

func postFormHTMX(t *testing.T, s http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func assertFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Reading %s: %v", path, err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("%s bytes differ from CLI output (want %d, got %d)", path, len(want), len(got))
	}
}

func readDirNames(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s) failed: %v", dir, err)
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names
}

func TestNormalizeFilename(t *testing.T) {
	c := &Character{ID: "id-1", Level: "4"}
	longOK := strings.Repeat("a", 251) + ".xml"
	longTooLong := strings.Repeat("a", 252) + ".xml"

	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty uses default", raw: "", want: "character_id-1_4.xml"},
		{name: "whitespace uses default", raw: "   ", want: "character_id-1_4.xml"},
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
			got, err := normalizeFilename(tt.raw, c)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("normalizeFilename(%q) = %q, want error", tt.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeFilename(%q) failed: %v", tt.raw, err)
			}
			if got != tt.want {
				t.Errorf("normalizeFilename(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestAssignUniqueNames(t *testing.T) {
	targets := []extractTarget{
		{Character: &Character{ID: "a"}, Dir: "/out", Name: "hero.xml"},
		{Character: &Character{ID: "b"}, Dir: "/out", Name: "Hero.XML"},
		{Character: &Character{ID: "c"}, Dir: "/out", Name: "hero.xml"},
		{Character: &Character{ID: "d"}, Dir: "/other", Name: "hero.xml"},
		{Character: &Character{ID: "e"}, Dir: "/out", Name: "hero_1.xml"},
	}
	want := []string{"hero.xml", "Hero_1.XML", "hero_2.xml", "hero.xml", "hero_1_1.xml"}

	assignUniqueNames(targets)

	for i := range targets {
		if targets[i].Name != want[i] {
			t.Errorf("target %d name = %q, want %q", i, targets[i].Name, want[i])
		}
	}
}

func TestExtractSelected(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":        {"id-a", "id-b"},
		"out":       {out},
		"file_id-a": {"alice.xml"},
		"file_id-b": {"bob.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"2 characters", out, "alice.xml", "bob.xml"} {
		if !strings.Contains(body, want) {
			t.Errorf("result body missing %q", want)
		}
	}

	want := fixtureCharacterBytes(t, fixture)
	assertFileBytes(t, filepath.Join(out, "alice.xml"), want["id-a"])
	assertFileBytes(t, filepath.Join(out, "bob.xml"), want["id-b"])
}

func TestExtractDefaultFilename(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":        {"id-a"},
		"out":       {out},
		"file_id-a": {""},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	assertFileBytes(t, filepath.Join(out, "character_id-a_3.xml"),
		fixtureCharacterBytes(t, fixture)["id-a"])
}

func TestExtractPerCharacterDirs(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	outDir := t.TempDir()
	dirB := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":        {"id-a", "id-b"},
		"out":       {outDir},
		"dir_id-b":  {dirB},
		"file_id-a": {"alice.xml"},
		"file_id-b": {"bob.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	want := fixtureCharacterBytes(t, fixture)
	assertFileBytes(t, filepath.Join(outDir, "alice.xml"), want["id-a"])
	assertFileBytes(t, filepath.Join(dirB, "bob.xml"), want["id-b"])
}

func TestExtractAll(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"all": {"1"},
		"out": {out},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	assertFileBytes(t, filepath.Join(out, "character_id-a_3.xml"),
		fixtureCharacterBytes(t, fixture)["id-a"])
	assertFileBytes(t, filepath.Join(out, "character_id-b_5.xml"),
		fixtureCharacterBytes(t, fixture)["id-b"])
}

func TestExtractOnly(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"only":      {"id-b"},
		"id":        {"id-a"},
		"out":       {out},
		"file_id-b": {"bob.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	assertFileBytes(t, filepath.Join(out, "bob.xml"),
		fixtureCharacterBytes(t, fixture)["id-b"])
	if _, err := os.Stat(filepath.Join(out, "character_id-a_3.xml")); !os.IsNotExist(err) {
		t.Errorf("only extraction wrote the unselected character")
	}
}

func TestExtractNoSelection(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{"out": {out}})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Select at least one character") {
		t.Errorf("error body missing selection guidance")
	}
	if names := readDirNames(t, out); len(names) != 0 {
		t.Errorf("files written without a selection: %v", names)
	}
}

func TestExtractUnknownID(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":  {"missing"},
		"out": {out},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not in the loaded campaign") {
		t.Errorf("error body missing unknown-character guidance")
	}
	if names := readDirNames(t, out); len(names) != 0 {
		t.Errorf("files written for an unknown ID: %v", names)
	}
}

func TestExtractBadOutDir(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	out := filepath.Join(t.TempDir(), "missing")

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":  {"id-a"},
		"out": {out},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "not an existing directory") {
		t.Errorf("error body missing directory guidance: %s", rec.Body.String())
	}
}

func TestExtractInvalidFilenameWritesNothing(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":        {"id-a", "id-b"},
		"out":       {out},
		"file_id-a": {"good.xml"},
		"file_id-b": {"../bad.xml"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "plain file name") {
		t.Errorf("error body missing filename guidance: %s", rec.Body.String())
	}
	if names := readDirNames(t, out); len(names) != 0 {
		t.Errorf("validation failure wrote files: %v", names)
	}
}

func TestExtractCollisions(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	out := t.TempDir()

	rec := postFormHTMX(t, s, "/extract", url.Values{
		"id":        {"id-a", "id-b"},
		"out":       {out},
		"file_id-a": {"hero.xml"},
		"file_id-b": {"hero.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"hero.xml", "hero_1.xml"} {
		if !strings.Contains(body, want) {
			t.Errorf("result body missing final name %q", want)
		}
	}
	want := fixtureCharacterBytes(t, fixture)
	assertFileBytes(t, filepath.Join(out, "hero.xml"), want["id-a"])
	assertFileBytes(t, filepath.Join(out, "hero_1.xml"), want["id-b"])
}

func TestExtractFullPagePreservesForm(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	out := t.TempDir()

	rec := postForm(t, s, "/extract", url.Values{
		"id":        {"id-a"},
		"out":       {out},
		"file_id-a": {"alice.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<!doctype html>",
		`id="extract-result"`,
		`name="file_id-a"`,
		`value="alice.xml"`,
		"checked",
		"1 character",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("full-page result missing %q", want)
		}
	}
	assertFileBytes(t, filepath.Join(out, "alice.xml"),
		fixtureCharacterBytes(t, fixture)["id-a"])
}

func TestExtractWithoutCampaign(t *testing.T) {
	rec := postFormHTMX(t, newServer(false), "/extract", url.Values{"id": {"id-a"}})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func readZipEntries(t *testing.T, data []byte) map[string][]byte {
	t.Helper()

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader() failed: %v", err)
	}

	entries := make(map[string][]byte, len(zr.File))
	for _, file := range zr.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("opening zip entry %q: %v", file.Name, err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("reading zip entry %q: %v", file.Name, err)
		}
		entries[file.Name] = body
	}
	return entries
}

func TestDownloadZip(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	workDir := t.TempDir()
	t.Chdir(workDir)

	rec := postForm(t, s, "/download", url.Values{
		"id":        {"id-a", "id-b"},
		"file_id-a": {"alice.xml"},
		"file_id-b": {"bob.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Errorf("Content-Type = %q, want application/zip", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "fg-characters.zip") {
		t.Errorf("Content-Disposition = %q, want fg-characters.zip", cd)
	}

	entries := readZipEntries(t, rec.Body.Bytes())
	want := fixtureCharacterBytes(t, fixture)
	if len(entries) != 2 {
		t.Fatalf("zip entries = %d, want 2", len(entries))
	}
	if !bytes.Equal(entries["alice.xml"], want["id-a"]) {
		t.Error("ZIP entry alice.xml bytes differ from CLI output")
	}
	if !bytes.Equal(entries["bob.xml"], want["id-b"]) {
		t.Error("ZIP entry bob.xml bytes differ from CLI output")
	}
	if names := readDirNames(t, workDir); len(names) != 0 {
		t.Errorf("ZIP download wrote files to disk: %v", names)
	}
}

// A single selected character downloads as raw XML so Safari's automatic ZIP
// extraction cannot discard the archive (FR-15, A-29).
func TestDownloadSingleCharacterXML(t *testing.T) {
	tests := []struct {
		name     string
		form     url.Values
		filename string
	}{
		{
			name:     "default filename",
			form:     url.Values{"id": {"id-a"}},
			filename: "character_id-a_3.xml",
		},
		{
			name: "edited filename",
			form: url.Values{
				"id":        {"id-a"},
				"file_id-a": {"alice.xml"},
			},
			filename: "alice.xml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := twoCharacterFixture(t)
			s := loadedServer(t, fixture)
			workDir := t.TempDir()
			t.Chdir(workDir)

			rec := postForm(t, s, "/download", tt.form)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
				t.Errorf("Content-Type = %q, want application/xml; charset=utf-8", ct)
			}
			mediaType, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
			if err != nil {
				t.Fatalf("Content-Disposition is not a valid media type: %v", err)
			}
			if mediaType != "attachment" {
				t.Errorf("Content-Disposition type = %q, want attachment", mediaType)
			}
			if name := params["filename"]; name != tt.filename {
				t.Errorf("Content-Disposition filename = %q, want %s", name, tt.filename)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}

			want := fixtureCharacterBytes(t, fixture)["id-a"]
			if !bytes.Equal(rec.Body.Bytes(), want) {
				t.Errorf("download bytes differ from CLI output (want %d, got %d)",
					len(want), rec.Body.Len())
			}
			if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(want)) {
				t.Errorf("Content-Length = %q, want %d", got, len(want))
			}
			if names := readDirNames(t, workDir); len(names) != 0 {
				t.Errorf("download wrote files to disk: %v", names)
			}
		})
	}
}

func TestDownloadZipCollisions(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	rec := postForm(t, s, "/download", url.Values{
		"id":        {"id-a", "id-b"},
		"file_id-a": {"hero.xml"},
		"file_id-b": {"hero.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	entries := readZipEntries(t, rec.Body.Bytes())
	for _, name := range []string{"hero.xml", "hero_1.xml"} {
		if _, ok := entries[name]; !ok {
			t.Errorf("ZIP missing collision entry %q (got %v)", name, zipNames(entries))
		}
	}
}

func zipNames(entries map[string][]byte) []string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	return names
}

func TestDownloadZipEntryNamesAreSafe(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	rec := postForm(t, s, "/download", url.Values{
		"id":        {"id-a", "id-b"},
		"file_id-a": {"Hero.XML"},
		"file_id-b": {"hero.xml"},
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	for name := range readZipEntries(t, rec.Body.Bytes()) {
		if name == "" || name == "." || name == ".." {
			t.Errorf("unsafe ZIP entry name %q", name)
		}
		if filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
			t.Errorf("ZIP entry %q is not a plain base name", name)
		}
		if !strings.HasSuffix(strings.ToLower(name), ".xml") {
			t.Errorf("ZIP entry %q does not end in .xml", name)
		}
	}
}

func TestDownloadInvalidFilename(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	rec := postForm(t, s, "/download", url.Values{
		"id":        {"id-a"},
		"file_id-a": {"../bad.xml"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "application/zip") {
		t.Errorf("Content-Type = %q, want an HTML error", ct)
	}
}

// Character downloads return the same filtered bytes as the CLI without
// writing them to disk (FR-29, A-28).
func TestCharacterDownload(t *testing.T) {
	fixture := twoCharacterFixture(t)
	s := loadedServer(t, fixture)
	workDir := t.TempDir()
	t.Chdir(workDir)

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/characters/id-a/download", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/xml; charset=utf-8", ct)
	}
	mediaType, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("Content-Disposition is not a valid media type: %v", err)
	}
	if mediaType != "attachment" {
		t.Errorf("Content-Disposition type = %q, want attachment", mediaType)
	}
	if name := params["filename"]; name != "character_id-a_3.xml" {
		t.Errorf("Content-Disposition filename = %q, want character_id-a_3.xml", name)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	want := fixtureCharacterBytes(t, fixture)["id-a"]
	if !bytes.Equal(rec.Body.Bytes(), want) {
		t.Errorf("download bytes differ from CLI output (want %d, got %d)", len(want), rec.Body.Len())
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(want)) {
		t.Errorf("Content-Length = %q, want %d", got, len(want))
	}
	if names := readDirNames(t, workDir); len(names) != 0 {
		t.Errorf("download wrote files to disk: %v", names)
	}
}

func TestCharacterDownloadCustomFilename(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	query := url.Values{"name": {"alice"}}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/characters/id-a/download?"+query.Encode(), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	_, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("Content-Disposition is not a valid media type: %v", err)
	}
	if name := params["filename"]; name != "alice.xml" {
		t.Errorf("Content-Disposition filename = %q, want alice.xml", name)
	}
}

func TestCharacterDownloadInvalidFilename(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	query := url.Values{"name": {"../alice.xml"}}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/characters/id-a/download?"+query.Encode(), nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "application/xml") {
		t.Errorf("Content-Type = %q, want an HTML error", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != "" {
		t.Errorf("Content-Disposition = %q, want no attachment", cd)
	}
}

func TestCharacterDownloadUnknownID(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/characters/missing/download", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Character not found") {
		t.Error("404 body missing character error")
	}
}

func TestCharacterDownloadWithoutCampaign(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet, "/characters/id-a/download", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No campaign") {
		t.Error("404 body missing campaign error")
	}
}

func TestDetailDownloadLink(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	req := httptest.NewRequest(http.MethodGet, "/characters/id-a", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Download XML",
		`<a class="fgce-button fgce-button--green" href="/characters/id-a/download?name=character_id-a_3.xml"`,
		`href="/characters/id-a/download?name=character_id-a_3.xml"`,
		`download="character_id-a_3.xml"`,
		`aria-label="Download Alice XML"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail download link missing %q", want)
		}
	}
	if strings.Contains(body, `hx-get="/characters/id-a/download`) {
		t.Error("download link uses hx-get; htmx would swap HTML instead of downloading")
	}
}

func TestDetailDownloadLinkUsesEditedFilename(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	query := url.Values{"name": {"alice"}}
	req := httptest.NewRequest(http.MethodGet, "/characters/id-a?"+query.Encode(), nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/characters/id-a/download?name=alice.xml"`,
		`download="alice.xml"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail download link missing %q", want)
		}
	}
}

func TestDetailDownloadLinkInvalidFilenameFallsBack(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	query := url.Values{"name": {"../alice.xml"}}
	req := httptest.NewRequest(http.MethodGet, "/characters/id-a?"+query.Encode(), nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `download="character_id-a_3.xml"`) {
		t.Error("invalid preview filename did not fall back to the default")
	}
}

func TestSaveDialog(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "characters"), 0o755); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}

	s := loadedServer(t, twoCharacterFixture(t))
	query := url.Values{"dir": {root}, "name": {"custom.xml"}, "id": {"id-a"}}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/save-dialog?"+query.Encode(), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Save Alice",
		root,
		"characters",
		"Parent directory",
		`name="filename"`,
		`value="custom.xml"`,
		"Use this location",
		`data-save-confirm`,
		`hx-target="#save-dialog"`,
		`data-character-id="id-a"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("save dialog missing %q", want)
		}
	}
	for _, unwanted := range []string{"<!DOCTYPE", "<html", "fgce-topbar"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("save dialog contains full-page markup %q", unwanted)
		}
	}
}

func TestSaveDialogInvalidDir(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	missing := filepath.Join(t.TempDir(), "missing")
	query := url.Values{"dir": {missing}, "name": {"custom.xml"}, "id": {"id-a"}}

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/save-dialog?"+query.Encode(), nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Could not open") {
		t.Errorf("save dialog error missing friendly guidance")
	}
}

func TestSaveDialogUnknownID(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	query := url.Values{"dir": {t.TempDir()}, "id": {"missing"}}

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/save-dialog?"+query.Encode(), nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestLibraryExtractionForm(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	s := loadedServer(t, twoCharacterFixture(t))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`action="/extract"`,
		`name="out"`,
		`value="` + workDir + `"`,
		`name="id"`,
		`value="id-a"`,
		`name="file_id-a"`,
		`value="character_id-a_3.xml"`,
		`name="dir_id-a"`,
		"Extract selected",
		"Extract all",
		"Download selection",
		"One character downloads as XML; two or more download as fg-characters.zip.",
		`aria-describedby="download-note"`,
		`id="download-note"`,
		`formaction="/download"`,
		`id="extract-result"`,
		`aria-live="polite"`,
		`id="save-dialog"`,
		`hx-target="#extract-result"`,
		`hx-swap="innerMorph"`,
		`hx-indicator="#extract-progress"`,
		`hx-disable="this"`,
		`data-save-dialog="id-a"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("library form missing %q", want)
		}
	}
}

func TestDetailExtractButton(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))

	req := httptest.NewRequest(http.MethodGet, "/characters/id-a", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Extract this character",
		`<button class="fgce-button fgce-button--secondary" type="submit" form="extract-form"`,
		`form="extract-form"`,
		`name="only"`,
		`value="id-a"`,
		`hx-target="#extract-result"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail extract button missing %q", want)
		}
	}
}
