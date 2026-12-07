package server_test

import (
	"archive/zip"
	"bytes"
	"html"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/server"
)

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
	assertFileBytes(t, filepath.Join(out, "db_id-a_3.xml"),
		fixtureCharacterBytes(t, fixture)["id-a"])
}

// TestCampaignBasenameDefaults covers A-1 and A-19: the server derives the
// default prefix from the campaign path everywhere a name is suggested or
// generated, preserving spaces and case.
func TestCampaignBasenameDefaults(t *testing.T) {
	source := twoCharacterFixture(t)
	body, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}
	campaign := filepath.Join(t.TempDir(), "Curse of Strahd.xml")
	if err := os.WriteFile(campaign, body, 0o644); err != nil {
		t.Fatalf("writing campaign: %v", err)
	}

	fixture := campaign
	s := loadedServer(t, fixture)
	out := t.TempDir()
	const defaultName = "Curse of Strahd_id-a_3.xml"

	rec := get(s, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `value="`+defaultName+`"`) {
		t.Errorf("library list missing default filename %q", defaultName)
	}

	dialog := get(s, "/save-dialog?"+url.Values{"dir": {out}, "id": {"id-a"}}.Encode())
	if dialog.Code != http.StatusOK {
		t.Fatalf("GET /save-dialog = %d, want 200", dialog.Code)
	}
	if !strings.Contains(dialog.Body.String(), `value="`+defaultName+`"`) {
		t.Errorf("save dialog missing default filename %q", defaultName)
	}

	extracted := postFormHTMX(t, s, "/extract", url.Values{
		"id":  {"id-a"},
		"out": {out},
	})
	if extracted.Code != http.StatusOK {
		t.Fatalf("POST /extract = %d, want 200; body: %s",
			extracted.Code, extracted.Body.String())
	}
	assertFileBytes(t, filepath.Join(out, defaultName),
		fixtureCharacterBytes(t, fixture)["id-a"])

	download := postForm(t, s, "/download", url.Values{"id": {"id-a"}})
	if download.Code != http.StatusOK {
		t.Fatalf("POST /download = %d, want 200; body: %s",
			download.Code, download.Body.String())
	}
	if _, ok := readZipEntries(t, download.Body.Bytes())[defaultName]; !ok {
		t.Errorf("ZIP missing default entry %q", defaultName)
	}

	xmlDownload := get(s, "/characters/id-a/download")
	if xmlDownload.Code != http.StatusOK {
		t.Fatalf("GET /characters/id-a/download = %d, want 200", xmlDownload.Code)
	}
	_, params, err := mime.ParseMediaType(xmlDownload.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("Content-Disposition is not a valid media type: %v", err)
	}
	if name := params["filename"]; name != defaultName {
		t.Errorf("Content-Disposition filename = %q, want %q", name, defaultName)
	}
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
	assertFileBytes(t, filepath.Join(out, "db_id-a_3.xml"),
		fixtureCharacterBytes(t, fixture)["id-a"])
	assertFileBytes(t, filepath.Join(out, "db_id-b_5.xml"),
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
	if _, err := os.Stat(filepath.Join(out, "db_id-a_3.xml")); !os.IsNotExist(err) {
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
	rec := postFormHTMX(t, server.New(server.Config{}), "/extract", url.Values{"id": {"id-a"}})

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

func assertAttachmentFilename(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()

	header := rec.Header().Get("Content-Disposition")
	mediatype, params, err := mime.ParseMediaType(header)
	if err != nil {
		t.Fatalf("ParseMediaType(%q) failed: %v", header, err)
	}
	if mediatype != "attachment" {
		t.Errorf("Content-Disposition type = %q, want attachment", mediatype)
	}
	if got := params["filename"]; got != want {
		t.Errorf("Content-Disposition filename = %q, want %q", got, want)
	}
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
	assertAttachmentFilename(t, rec, "db-characters.zip")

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

// campaignNamed writes the standard one-character body to a campaign file with
// the given basename.
func campaignNamed(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	body := `<?xml version="1.0"?><root><charsheet>
		<id-a><name>Alice</name><level>3</level></id-a>
	</charsheet></root>`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing campaign %s: %v", name, err)
	}
	return path
}

// TestDownloadZipNameFromCampaignFile covers the accepted naming table and the
// header-safety rules: the response filename and the toolbar note both derive
// from the campaign file's extension-stripped basename (FR-32, A-32).
func TestDownloadZipNameFromCampaignFile(t *testing.T) {
	tests := []struct {
		name string
		file string
		want string
	}{
		{name: "plain basename", file: "db.xml", want: "db-characters.zip"},
		{name: "spaces and case", file: "Curse of Strahd.xml", want: "Curse of Strahd-characters.zip"},
		{name: "multiple dots", file: "my.campaign.xml", want: "my.campaign-characters.zip"},
		{name: "quotes", file: `my "campaign".xml`, want: `my "campaign"-characters.zip`},
		{name: "non ASCII", file: "Curse ü.xml", want: "Curse ü-characters.zip"},
		{name: "no extension", file: "db", want: "db-characters.zip"},
		{name: "empty stem falls back", file: ".xml", want: "characters.zip"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := loadedServer(t, campaignNamed(t, tt.file))

			rec := postForm(t, s, "/download", url.Values{"id": {"id-a"}})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
			}
			assertAttachmentFilename(t, rec, tt.want)

			body := get(s, "/").Body.String()
			note := "Always saves " + tt.want + "."
			if !strings.Contains(body, html.EscapeString(note)) {
				t.Errorf("toolbar note missing %q", note)
			}
		})
	}
}

// The archive name is the same whether the campaign arrived at startup or
// through the loader (A-32).
func TestDownloadZipNameMatchesLoaderAndStartup(t *testing.T) {
	form := url.Values{"all": {"1"}}

	startup := postForm(t, loadedServer(t, fixturePath), "/download", form)
	if startup.Code != http.StatusOK {
		t.Fatalf("startup status = %d, want 200; body: %s", startup.Code, startup.Body.String())
	}

	loader := server.New(server.Config{})
	if rec := postForm(t, loader, "/campaign", url.Values{"path": {fixturePath}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("load status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	loaded := postForm(t, loader, "/download", form)
	if loaded.Code != http.StatusOK {
		t.Fatalf("loader status = %d, want 200; body: %s", loaded.Code, loaded.Body.String())
	}

	assertAttachmentFilename(t, startup, "db-characters.zip")
	assertAttachmentFilename(t, loaded, "db-characters.zip")
	if got := loaded.Header().Get("Content-Disposition"); got != startup.Header().Get("Content-Disposition") {
		t.Errorf("loader Content-Disposition = %q, want %q", got, startup.Header().Get("Content-Disposition"))
	}
	if body := get(loader, "/").Body.String(); !strings.Contains(body, "Always saves db-characters.zip.") {
		t.Error("loader library note does not match the download name")
	}
}

// A single selected character is still a ZIP, with one entry. The Safari
// auto-extract caveat is handled by documentation, not by changing the response
// type (FR-15, A-29).
func TestDownloadSingleCharacterZip(t *testing.T) {
	tests := []struct {
		name      string
		form      url.Values
		entryName string
	}{
		{
			name:      "default filename",
			form:      url.Values{"id": {"id-a"}},
			entryName: "db_id-a_3.xml",
		},
		{
			name: "edited filename",
			form: url.Values{
				"id":        {"id-a"},
				"file_id-a": {"alice.xml"},
			},
			entryName: "alice.xml",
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
			if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
				t.Errorf("Content-Type = %q, want application/zip", ct)
			}
			assertAttachmentFilename(t, rec, "db-characters.zip")
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}
			if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(rec.Body.Len()) {
				t.Errorf("Content-Length = %q, want %d", got, rec.Body.Len())
			}

			entries := readZipEntries(t, rec.Body.Bytes())
			if len(entries) != 1 {
				t.Fatalf("zip entries = %d, want 1", len(entries))
			}
			want := fixtureCharacterBytes(t, fixture)["id-a"]
			if !bytes.Equal(entries[tt.entryName], want) {
				t.Errorf("ZIP entry %s bytes differ from CLI output", tt.entryName)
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

	rec := get(s, "/characters/id-a/download")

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
	if name := params["filename"]; name != "db_id-a_3.xml" {
		t.Errorf("Content-Disposition filename = %q, want db_id-a_3.xml", name)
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

	rec := get(s, "/characters/id-a/download?"+query.Encode())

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

	rec := get(s, "/characters/id-a/download?"+query.Encode())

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

	rec := get(s, "/characters/missing/download")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Character not found") {
		t.Error("404 body missing character error")
	}
}

func TestCharacterDownloadWithoutCampaign(t *testing.T) {
	rec := get(server.New(server.Config{}), "/characters/id-a/download")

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
		`<a class="fgce-button fgce-button--green" href="/characters/id-a/download?name=db_id-a_3.xml"`,
		`href="/characters/id-a/download?name=db_id-a_3.xml"`,
		`download="db_id-a_3.xml"`,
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
	if !strings.Contains(rec.Body.String(), `download="db_id-a_3.xml"`) {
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

	rec := get(s, "/save-dialog?"+query.Encode())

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

	rec := get(s, "/save-dialog?"+query.Encode())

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

	rec := get(s, "/save-dialog?"+query.Encode())

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestOutputDialog(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "characters"), 0o755); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "a&b"), 0o755); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "hidden.xml"), []byte("<root/>"), 0o600,
	); err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}
	before := dirNames(t, root)

	s := loadedServer(t, twoCharacterFixture(t))
	rec := get(s, "/output-dialog?"+url.Values{"dir": {root}}.Encode())

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Choose output directory",
		`data-output-dialog-content`,
		"Current directory:",
		root,
		"characters/",
		"a&amp;b/",
		"Parent directory",
		"Use this directory",
		`data-output-confirm`,
		`data-dir="` + root + `"`,
		"Cancel",
		`hx-target="#output-dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("output dialog missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"hidden.xml",
		"a&b/",
		`name="filename"`,
		"<!DOCTYPE",
		"<html",
		"fgce-topbar",
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("output dialog contains %q", unwanted)
		}
	}

	if after := dirNames(t, root); !slices.Equal(before, after) {
		t.Errorf("GET /output-dialog changed the directory: %v -> %v", before, after)
	}
}

func TestOutputDialogInvalidDir(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	if err := os.Mkdir(filepath.Join(workDir, "child"), 0o755); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}
	file := filepath.Join(workDir, "db.xml")
	if err := os.WriteFile(file, []byte("<root/>"), 0o600); err != nil {
		t.Fatalf("WriteFile() failed: %v", err)
	}

	s := loadedServer(t, twoCharacterFixture(t))
	tests := []struct {
		name string
		dir  string
	}{
		{name: "missing", dir: filepath.Join(workDir, "missing")},
		{name: "nul", dir: "bad\x00dir"},
		{name: "not a directory", dir: file},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(s, "/output-dialog?"+url.Values{"dir": {tt.dir}}.Encode())

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s",
					rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range []string{
				"Choose output directory",
				"Could not open that directory",
				workDir,
				"child/",
				"Parent directory",
				`hx-target="#output-dialog"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("error dialog missing %q", want)
				}
			}
		})
	}
}

func TestOutputDialogUnreadableDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a mode-0000 directory")
	}

	root := t.TempDir()
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	s := loadedServer(t, twoCharacterFixture(t))
	rec := get(s, "/output-dialog?"+url.Values{"dir": {locked}}.Encode())

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body: %s",
			rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), locked) {
		t.Error("500 dialog leaked the filesystem path")
	}
}

func TestLibraryShowsOutputDirectoryBrowse(t *testing.T) {
	s := loadedServer(t, twoCharacterFixture(t))
	rec := get(s, "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="output-dir"`,
		`name="out"`,
		`data-output-dialog`,
		`hx-get="/output-dialog"`,
		`hx-target="#output-dialog"`,
		`hx-swap="innerHTML"`,
		`aria-haspopup="dialog"`,
		`id="output-dialog"`,
		`class="fgce-dialog"`,
		`aria-labelledby="output-dialog-title"`,
		`>Browse…</button>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("library page missing %q", want)
		}
	}
}

// dirNames lists a directory's entry names for read-only assertions.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s) failed: %v", dir, err)
	}
	names := make([]string, len(entries))
	for i := range entries {
		names[i] = entries[i].Name()
	}
	return names
}

func TestLibraryExtractionForm(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	s := loadedServer(t, twoCharacterFixture(t))

	rec := get(s, "/")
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
		`value="db_id-a_3.xml"`,
		`name="dir_id-a"`,
		"Extract selected",
		"Extract all",
		"Download ZIP",
		"Always saves db-characters.zip. On macOS Safari, disable “Open safe files after downloading” to keep the archive.",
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
