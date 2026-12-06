package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// loadedServer returns a server with a parsed campaign from the given fixture.
func loadedServer(t *testing.T, fixture string) *server {
	t.Helper()

	campaign, err := loadCampaign(fixture)
	if err != nil {
		t.Fatalf("loadCampaign(%q) failed: %v", fixture, err)
	}
	s := newServer(false)
	s.SetCampaign(campaign)
	return s
}

func postForm(t *testing.T, s http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestServeEmptyLoader(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Load a Campaign",
		"No campaign loaded",
		`name="path"`,
		`action="/campaign"`,
		`href="/browse"`,
		"Browse…",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("loader body missing %q", want)
		}
	}
}

func TestLoadCampaignRoute(t *testing.T) {
	s := newServer(false)

	rec := postForm(t, s, "/campaign", url.Values{"path": {"tests/db.xml"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "/" {
		t.Errorf("Location = %q, want /", got)
	}

	campaign := s.Campaign()
	if campaign == nil {
		t.Fatal("campaign was not loaded")
	}
	wantPath, err := filepath.Abs("tests/db.xml")
	if err != nil {
		t.Fatalf("filepath.Abs() failed: %v", err)
	}
	if campaign.Path != wantPath {
		t.Errorf("Path = %q, want %q", campaign.Path, wantPath)
	}
	if len(campaign.Characters) != 1 {
		t.Errorf("len(Characters) = %d, want 1", len(campaign.Characters))
	}

	// A second load must be rejected and must keep the first campaign.
	rec = postForm(t, s, "/campaign", url.Values{"path": {"tests/db.xml"}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("second load status = %d, want 409", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "already loaded") {
		t.Errorf("409 body missing explanation")
	}
	if got := s.Campaign().Path; got != campaign.Path {
		t.Errorf("campaign path changed after 409: %q -> %q", campaign.Path, got)
	}
}

func TestLoadCampaignRouteInvalidPathKeepsServerAlive(t *testing.T) {
	s := newServer(false)
	missing := filepath.Join(t.TempDir(), "missing.xml")

	rec := postForm(t, s, "/campaign", url.Values{"path": {missing}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Could not load") {
		t.Errorf("400 body missing friendly error")
	}
	if s.Campaign() != nil {
		t.Error("campaign was loaded for an invalid path")
	}

	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET / after bad load = %d, want 200", rec.Code)
	}
}

func TestBrowse(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "characters"), 0o755); err != nil {
		t.Fatalf("Mkdir() failed: %v", err)
	}
	for name, body := range map[string]string{
		"db.xml":    "<root/>",
		"notes.txt": "ignore me",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatalf("WriteFile(%q) failed: %v", name, err)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/browse?path="+url.QueryEscape(root), nil)
	newServer(false).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Browse for db.xml",
		root,
		"characters",
		"db.xml",
		"Parent directory",
		`action="/campaign"`,
		`name="path"`,
		"Use this file",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("browse body missing %q", want)
		}
	}
	if strings.Contains(body, "notes.txt") {
		t.Error("browse body lists a non-XML file")
	}
	if !strings.Contains(body, url.QueryEscape(filepath.Join(root, "characters"))) {
		t.Error("browse body missing escaped directory link")
	}
}

func TestBrowseInvalidPath(t *testing.T) {
	rec := httptest.NewRecorder()
	missing := filepath.Join(t.TempDir(), "missing")
	req := httptest.NewRequest(http.MethodGet, "/browse?path="+url.QueryEscape(missing), nil)
	newServer(false).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Could not open") {
		t.Error("browse error body missing friendly error")
	}
}

func TestBrowseRedirectsWhenLoaded(t *testing.T) {
	s := loadedServer(t, "tests/db.xml")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/browse", nil))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/" {
		t.Errorf("Location = %q, want /", got)
	}
}

func TestIndexListsCharacters(t *testing.T) {
	fixture := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name><level>3</level></id-1>
		<id-2><name>Bob</name><level>5</level></id-2>
		<id-3><level>1</level></id-3>
	</charsheet></root>`)
	s := loadedServer(t, fixture)

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Characters",
		"Alice",
		"Bob",
		"id-1",
		"id-2",
		"id-3",
		"Level 3",
		"Level 5",
		"3 characters",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index body missing %q", want)
		}
	}
	if strings.Index(body, "Alice") > strings.Index(body, "Bob") {
		t.Error("characters are not rendered in document order")
	}
}

func TestCharacterDetail(t *testing.T) {
	s := loadedServer(t, "tests/db.xml")

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/characters/id-00001", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<!doctype html>",
		"fgce-topbar",
		"Jugador Uno",
		"id-00001",
		"Level 4",
		"Proficiency bonus",
		"Filtered XML",
		"&lt;id-00001",
		"&lt;name type=",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail body missing %q", want)
		}
	}
}

func TestFragmentNegotiation(t *testing.T) {
	s := loadedServer(t, "tests/db.xml")

	req := httptest.NewRequest(http.MethodGet, "/characters/id-00001", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Jugador Uno", "Filtered XML", "&lt;id-00001"} {
		if !strings.Contains(body, want) {
			t.Errorf("fragment body missing %q", want)
		}
	}
	for _, unwanted := range []string{"<!DOCTYPE", "<html", "fgce-topbar", "Load a Campaign"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("fragment body contains full-page markup %q", unwanted)
		}
	}
}

func TestCharacterDetailEscapesXML(t *testing.T) {
	fixture := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-x><name>Bob &amp; Sue</name><level>2</level><notes>&lt;script&gt;alert(1)&lt;/script&gt;</notes></id-x>
	</charsheet></root>`)
	s := loadedServer(t, fixture)

	req := httptest.NewRequest(http.MethodGet, "/characters/id-x", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Bob &amp; Sue",
		"&amp;lt;script&amp;gt;alert(1)&amp;lt;/script&amp;gt;",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("escaped detail body missing %q", want)
		}
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("detail body renders character XML as live markup")
	}
}

func TestCharacterDetailNotFound(t *testing.T) {
	s := loadedServer(t, "tests/db.xml")

	for _, id := range []string{"missing", "id-00002"} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/characters/"+id, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET /characters/%s status = %d, want 404", id, rec.Code)
		}
	}
}

func TestCharacterDetailWithoutCampaign(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/characters/id-1", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Character not found") {
		t.Error("404 body missing character error")
	}
}

func TestNoExternalAssets(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()
	if !strings.Contains(body, "/static/js/htmx.min.js") {
		t.Error("page does not load vendored htmx")
	}
	for _, unwanted := range []string{"unpkg.com", "cdn.jsdelivr.net", "cdnjs.cloudflare.com", "fonts.googleapis.com"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("page references external asset host %q", unwanted)
		}
	}

	for _, path := range []string{
		"/static/js/htmx.min.js",
		"/static/js/HTMX-LICENSE.txt",
		"/static/js/HTMX_VERSION",
		"/static/css/tokens.css",
		"/static/css/app.css",
		"/static/js/app.js",
		"/static/images/logo.svg",
	} {
		rec := httptest.NewRecorder()
		newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rec.Code)
		}
	}

	versionRec := httptest.NewRecorder()
	newServer(false).ServeHTTP(versionRec, httptest.NewRequest(http.MethodGet, "/static/js/HTMX_VERSION", nil))
	version := strings.TrimSpace(versionRec.Body.String())
	if version == "" || strings.Count(version, ".") != 2 {
		t.Fatalf("HTMX_VERSION = %q, want x.y.z", version)
	}

	rec = httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/js/HTMX-LICENSE.txt", nil))
	for _, want := range []string{version, "Zero-Clause BSD"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("htmx license missing %q", want)
		}
	}

	logoRec := httptest.NewRecorder()
	newServer(false).ServeHTTP(logoRec, httptest.NewRequest(http.MethodGet, "/static/images/logo.svg", nil))
	if !strings.Contains(logoRec.Body.String(), "EXTRACTOR") {
		t.Error("logo does not match the docs-site wordmark")
	}
}
