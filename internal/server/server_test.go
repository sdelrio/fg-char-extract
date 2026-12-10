package server_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/auth"
	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/logging"
	"github.com/sdelrio/fg-char-extract/internal/server"
)

const (
	fixturePath = "../../testdata/db.xml"
	wantCSP     = "default-src 'self'; img-src 'self' data:; style-src 'self'; " +
		"script-src 'self'; connect-src 'self'; frame-ancestors 'none'"
)

func writeFixture(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "db.xml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}
	return path
}

// twoCharacterFixture writes a campaign with two characters in document order.
func twoCharacterFixture(t *testing.T) string {
	t.Helper()

	return writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-a><name>Alice</name><level>3</level></id-a>
		<id-b><name>Bob</name><level>5</level></id-b>
	</charsheet></root>`)
}

// loadedServer returns a server with a parsed campaign from the given fixture.
func loadedServer(t *testing.T, fixture string) *server.Server {
	t.Helper()

	campaign, err := character.LoadCampaign(fixture)
	if err != nil {
		t.Fatalf("LoadCampaign(%q) failed: %v", fixture, err)
	}
	s := server.New(server.Config{})
	s.SetCampaign(campaign)
	return s
}

// tokenServer returns a server that requires token authentication.
func tokenServer(t *testing.T) (*server.Server, string) {
	t.Helper()

	token, err := auth.GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}
	s := server.New(server.Config{})
	s.SetToken(token)
	return s, token
}

// fixtureCharacterBytes returns the CLI bytes for every character in a fixture.
func fixtureCharacterBytes(t *testing.T, fixture string) map[string][]byte {
	t.Helper()

	campaign, err := character.LoadCampaign(fixture)
	if err != nil {
		t.Fatalf("LoadCampaign(%q) failed: %v", fixture, err)
	}

	out := make(map[string][]byte, len(campaign.Characters))
	for i := range campaign.Characters {
		var buf bytes.Buffer
		if err := character.Encode(&buf, &campaign.Characters[i]); err != nil {
			t.Fatalf("Encode(%q) failed: %v", campaign.Characters[i].ID, err)
		}
		out[campaign.Characters[i].ID] = buf.Bytes()
	}
	return out
}

func postForm(t *testing.T, s http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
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

func assertSecurityHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if got := rec.Header().Get("Content-Security-Policy"); got != wantCSP {
		t.Errorf("Content-Security-Policy = %q, want %q", got, wantCSP)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}
}

func get(s http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestRouterIndexEmpty(t *testing.T) {
	rec := get(server.New(server.Config{}), "/")

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/campaign" {
		t.Errorf("Location = %q, want /campaign", got)
	}
}

func TestCampaignPageEmpty(t *testing.T) {
	rec := get(server.New(server.Config{}), "/campaign")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	body := rec.Body.String()
	for _, want := range []string{"FG Character Extractor", "No campaign loaded", `href="/campaign"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestRouterIndexLoaded(t *testing.T) {
	s := server.New(server.Config{})
	s.SetCampaign(&character.Campaign{
		Path:       "/tmp/campaign/db.xml",
		Characters: []character.Character{{ID: "id-1", Name: "Alice"}},
	})

	rec := get(s, "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Alice") {
		t.Error("body missing the character roster")
	}
	if strings.Contains(body, "/tmp/campaign/db.xml") {
		t.Error("characters page still shows the campaign path")
	}

	rec = get(s, "/campaign")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /campaign status = %d, want 200", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, "/tmp/campaign/db.xml") {
		t.Errorf("campaign page missing the path")
	}
	if !strings.Contains(body, "1 character") {
		t.Errorf("campaign page missing the character count")
	}
	if !strings.Contains(body, `href="/load"`) {
		t.Error("campaign page missing the Load another… action")
	}
}

func TestServerShowsVersion(t *testing.T) {
	s := server.New(server.Config{Version: "v9.9.9"})

	for _, target := range []string{"/campaign", "/browse", "/missing"} {
		rec := get(s, target)

		if !strings.Contains(rec.Body.String(), "Version v9.9.9") {
			t.Errorf("GET %s body missing version", target)
		}
	}
}

func TestRouterStaticCache(t *testing.T) {
	tests := []struct {
		name   string
		dev    bool
		wantCC string
	}{
		{name: "release", dev: false, wantCC: "public, max-age=86400"},
		{name: "dev", dev: true, wantCC: "no-cache"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(server.New(server.Config{Dev: tt.dev}), "/static/css/app.css")

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
				t.Errorf("Content-Type = %q, want text/css", ct)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != tt.wantCC {
				t.Errorf("Cache-Control = %q, want %q", cc, tt.wantCC)
			}
			if rec.Body.Len() == 0 {
				t.Error("body is empty, want embedded CSS")
			}
		})
	}
}

func TestStaticServesFavicon(t *testing.T) {
	rec := get(server.New(server.Config{}), "/static/favicon.svg")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Errorf("Content-Type = %q, want image/svg+xml", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Errorf("Cache-Control = %q, want public, max-age=86400", cc)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "FG Character Extractor</title>") {
		t.Errorf("favicon body missing the branded title: %q", body)
	}

	want, err := os.ReadFile("../../docs-site/public/favicon.svg")
	if err != nil {
		t.Fatalf("reading docs-site favicon: %v", err)
	}
	if body != string(want) {
		t.Error("embedded favicon differs from docs-site/public/favicon.svg")
	}
}

func TestRouterStaticMissing(t *testing.T) {
	rec := get(server.New(server.Config{}), "/static/css/missing.css")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestRouterNotFound(t *testing.T) {
	rec := get(server.New(server.Config{}), "/nope")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
}

func TestRouterMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	server.New(server.Config{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

func TestServeEmptyLoader(t *testing.T) {
	rec := get(server.New(server.Config{}), "/campaign")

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
	s := server.New(server.Config{})

	rec := postForm(t, s, "/campaign", url.Values{"path": {fixturePath}})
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
	wantPath, err := filepath.Abs(fixturePath)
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
	rec = postForm(t, s, "/campaign", url.Values{"path": {fixturePath}})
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
	s := server.New(server.Config{})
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

	if rec := get(s, "/campaign"); rec.Code != http.StatusOK {
		t.Errorf("GET /campaign after bad load = %d, want 200", rec.Code)
	}
}

// TestLoadCampaignRouteRejectsNonCampaign covers FR-42: a wrong document
// element or missing character section returns 400 with the specific copy,
// preserves the submitted path, and never installs a campaign.
func TestLoadCampaignRouteRejectsNonCampaign(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "html document",
			body: `<!DOCTYPE html><html><body>not a campaign</body></html>`,
			want: []string{
				"That file is not a Fantasy Grounds campaign database.",
				"not an exported character or another XML file.",
			},
		},
		{
			name: "root without a character section",
			body: `<root><character><id-1/></character></root>`,
			want: []string{
				"That file is not a Fantasy Grounds campaign database.",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := server.New(server.Config{})
			path := writeFixture(t, tt.body)

			rec := postForm(t, s, "/campaign", url.Values{"path": {path}})

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range append(tt.want, `value="`+path+`"`) {
				if !strings.Contains(body, want) {
					t.Errorf("400 body missing %q", want)
				}
			}
			if s.Campaign() != nil {
				t.Error("campaign was installed for a non-campaign file")
			}
		})
	}
}

// TestLoadCampaignRouteRejectsEmptyCampaign covers FR-42: a character section
// with no entries is its own 400 case.
func TestLoadCampaignRouteRejectsEmptyCampaign(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty charsheet", body: `<root><charsheet/></root>`},
		{name: "public only", body: `<root><charsheet><public><id-1/></public></charsheet></root>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := server.New(server.Config{})
			path := writeFixture(t, tt.body)

			rec := postForm(t, s, "/campaign", url.Values{"path": {path}})

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range []string{
				"That campaign database has no characters to extract.",
				"Create a character in Fantasy Grounds and load the file again.",
				`value="` + path + `"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("400 body missing %q", want)
				}
			}
			if s.Campaign() != nil {
				t.Error("campaign was installed for an empty campaign")
			}
		})
	}
}

// TestLoadCampaignReplaceRejectsInvalidKeepsCurrent covers the replace flow:
// the 400 body stays a switch form carrying the submitted path and replace=1,
// and the previously loaded campaign is untouched.
func TestLoadCampaignReplaceRejectsInvalidKeepsCurrent(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "non-campaign",
			body: `<note/>`,
			want: "That file is not a Fantasy Grounds campaign database.",
		},
		{
			name: "empty campaign",
			body: `<root><charsheet/></root>`,
			want: "That campaign database has no characters to extract.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := loadedServer(t, fixturePath)
			before := s.Campaign()
			path := writeFixture(t, tt.body)

			rec := postForm(t, s, "/campaign", url.Values{
				"path":    {path},
				"replace": {"1"},
			})

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			for _, want := range []string{
				tt.want,
				`name="replace"`,
				`value="1"`,
				`value="` + path + `"`,
				">Replace campaign</button>",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("replacement error body missing %q", want)
				}
			}
			if s.Campaign() != before {
				t.Error("a failed replacement swapped the campaign")
			}
		})
	}
}

// TestServerDiagnosticsRouteByLevel covers the injected logger: warnings go to
// stderr while informational campaign loads go to stdout.
func TestServerDiagnosticsRouteByLevel(t *testing.T) {
	var stdout, stderr bytes.Buffer
	s := server.New(server.Config{Logger: logging.New(&stdout, &stderr)})
	missing := filepath.Join(t.TempDir(), "missing.xml")

	postForm(t, s, "/campaign", url.Values{"path": {missing}})

	if !strings.Contains(stderr.String(), "Campaign load failed") {
		t.Errorf("stderr = %q, want the warning", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	postForm(t, s, "/campaign", url.Values{"path": {fixturePath}})

	if !strings.Contains(stdout.String(), "Campaign loaded") {
		t.Errorf("stdout = %q, want the info record", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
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

	rec := get(server.New(server.Config{}), "/browse?path="+url.QueryEscape(root))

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
	missing := filepath.Join(t.TempDir(), "missing")
	rec := get(server.New(server.Config{}), "/browse?path="+url.QueryEscape(missing))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Could not open") {
		t.Error("browse error body missing friendly error")
	}
}

func TestLoadRouteWhenEmpty(t *testing.T) {
	rec := get(server.New(server.Config{}), "/load")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Load a Campaign", "No campaign loaded", `name="path"`} {
		if !strings.Contains(body, want) {
			t.Errorf("empty /load body missing %q", want)
		}
	}
	if strings.Contains(body, `name="replace"`) {
		t.Error("empty /load offers a replace field")
	}
}

func TestLoadRouteWhenLoaded(t *testing.T) {
	s := loadedServer(t, fixturePath)
	rec := get(s, "/load")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	wantPath, err := filepath.Abs(fixturePath)
	if err != nil {
		t.Fatalf("filepath.Abs() failed: %v", err)
	}
	for _, want := range []string{
		`value="` + wantPath + `"`,
		`name="replace"`,
		`value="1"`,
		"replaces the current campaign",
		"selection and filename edits",
		">Replace campaign</button>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("switch loader missing %q", want)
		}
	}
	if strings.Contains(body, "No campaign loaded") {
		t.Error("switch loader still claims no campaign is loaded")
	}
}

func TestLoadCampaignReplaceSwapsCampaign(t *testing.T) {
	first := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-a><name>Alice</name><level>3</level></id-a>
	</charsheet></root>`)
	second := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-b><name>Brin</name><level>4</level></id-b>
		<id-c><name>Cleo</name><level>2</level></id-c>
	</charsheet></root>`)
	s := loadedServer(t, first)

	rec := postForm(t, s, "/campaign", url.Values{
		"path":    {second},
		"replace": {"1"},
	})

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
	wantPath, err := filepath.Abs(second)
	if err != nil {
		t.Fatalf("filepath.Abs() failed: %v", err)
	}
	if campaign.Path != wantPath {
		t.Errorf("Path = %q, want %q", campaign.Path, wantPath)
	}
	if len(campaign.Characters) != 2 {
		t.Errorf("len(Characters) = %d, want 2", len(campaign.Characters))
	}
	if got := campaign.Characters[0].Name; got != "Brin" {
		t.Errorf("first character = %q, want Brin", got)
	}
}

func TestLoadCampaignReplaceFailureKeepsCurrent(t *testing.T) {
	s := loadedServer(t, fixturePath)
	before := s.Campaign()
	missing := filepath.Join(t.TempDir(), "missing.xml")

	rec := postForm(t, s, "/campaign", url.Values{
		"path":    {missing},
		"replace": {"1"},
	})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Could not load",
		`name="replace"`,
		`value="1"`,
		`value="` + missing + `"`,
		">Replace campaign</button>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("replacement error body missing %q", want)
		}
	}
	if s.Campaign() != before {
		t.Error("a failed replacement swapped the campaign")
	}
}

func TestBrowseWorksWhenLoaded(t *testing.T) {
	s := loadedServer(t, fixturePath)
	dir := t.TempDir()
	file := filepath.Join(dir, "campaign.xml")
	if err := os.WriteFile(file, []byte(`<?xml version="1.0"?><root><charsheet/></root>`), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	rec := get(s, "/browse?path="+url.QueryEscape(dir))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (no redirect while loaded)", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"campaign.xml",
		"Use this file",
		`name="replace"`,
		`value="1"`,
		`href="/load"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("loaded browse body missing %q", want)
		}
	}
	if got := rec.Header().Get("Location"); got != "" {
		t.Errorf("Location = %q, want no redirect", got)
	}
}

func TestIndexListsCharacters(t *testing.T) {
	fixture := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name><level>3</level></id-1>
		<id-2><name>Bob</name><level>5</level></id-2>
		<id-3><level>1</level></id-3>
	</charsheet></root>`)
	s := loadedServer(t, fixture)

	rec := get(s, "/")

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

func TestIndexListsClassSummaries(t *testing.T) {
	fixture := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-multi><name>Mira</name><level>7</level><classes>
			<id-00001><level>4</level><name>Barbarian</name></id-00001>
			<id-00002><level>3</level><name>Wizard</name></id-00002>
		</classes></id-multi>
		<id-plain><name>Pip</name><level>2</level></id-plain>
	</charsheet></root>`)
	s := loadedServer(t, fixture)

	body := get(s, "/").Body.String()

	for _, want := range []string{
		"Mira",
		"Barbarian 4 / Wizard 3",
		"Pip",
		"Level 2",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("index body missing %q", want)
		}
	}
	if strings.Contains(body, "Level 7") {
		t.Error("multiclass row still shows the total level instead of classes")
	}
}

func TestCharacterDetail(t *testing.T) {
	s := loadedServer(t, fixturePath)

	rec := get(s, "/characters/id-00001")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<!doctype html>",
		"fgce-topbar",
		"Jugador Uno",
		"id-00001",
		"<dt>Class</dt>",
		"Barbarian 4",
		"<dt>PROF</dt>",
		"<dd>+2</dd>",
		"<h3 class=\"fgce-subheading\">Abilities</h3>",
		"<dt>STR</dt>",
		"<dd>+3</dd>",
		"<dt>CHA</dt>",
		"<dd>+0</dd>",
		"<dt>XP</dt>",
		"<dd class=\"fgce-xp-value\">0</dd>",
		"<dt>XP NEEDED</dt>",
		"<dd class=\"fgce-xp-value\">6,500</dd>",
		"Filtered XML",
		"&lt;id-00001",
		"&lt;name type=",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail body missing %q", want)
		}
	}
	if strings.Contains(body, "Proficiency bonus") {
		t.Error("detail body still shows the long proficiency label")
	}
}

// TestDetailSkillTotalsMatchGolden covers FR-35/A-36: the preview's skill
// totals equal the <total> values the encoder writes into the golden file.
func TestDetailSkillTotalsMatchGolden(t *testing.T) {
	s := loadedServer(t, fixturePath)

	rec := get(s, "/characters/id-00001")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	if !strings.Contains(body, `<h3 class="fgce-subheading">Skills</h3>`) {
		t.Fatal("detail body missing the Skills heading")
	}

	skillPattern := regexp.MustCompile(
		`<span class="fgce-skill-total">([+-]\d+)</span>\s*` +
			`<span class="fgce-skill-name">([^<]+)</span>`)
	rendered := skillPattern.FindAllStringSubmatch(body, -1)
	if len(rendered) != 5 {
		t.Fatalf("rendered %d skills, want 5", len(rendered))
	}

	goldenBytes, err := os.ReadFile("../../testdata/expected_character_id-00001_4.xml")
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}
	golden := string(goldenBytes)
	start := strings.Index(golden, "<skilllist>")
	end := strings.Index(golden, "</skilllist>")
	if start < 0 || end < start {
		t.Fatal("golden file has no skilllist section")
	}
	block := golden[start:end]
	entryPattern := regexp.MustCompile(
		`(?s)<name type="string">([^<]+)</name>.*?` +
			`<total type="number">(-?\d+)</total>`)
	entries := entryPattern.FindAllStringSubmatch(block, -1)
	if len(entries) != len(rendered) {
		t.Fatalf("golden has %d skills, rendered %d", len(entries), len(rendered))
	}

	for i, entry := range entries {
		wantName := entry[1]
		wantTotal, err := strconv.Atoi(entry[2])
		if err != nil {
			t.Fatalf("parsing golden total %q: %v", entry[2], err)
		}
		renderedTotal, err := strconv.Atoi(rendered[i][1])
		if err != nil {
			t.Fatalf("parsing rendered total %q: %v", rendered[i][1], err)
		}
		if rendered[i][2] != wantName {
			t.Errorf("skill %d name = %q, want %q", i, rendered[i][2], wantName)
		}
		if renderedTotal != wantTotal {
			t.Errorf("skill %q rendered total = %d, golden = %d",
				wantName, renderedTotal, wantTotal)
		}
	}
}

func TestFragmentNegotiation(t *testing.T) {
	s := loadedServer(t, fixturePath)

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
	s := loadedServer(t, fixturePath)

	for _, id := range []string{"missing", "id-00002"} {
		rec := get(s, "/characters/"+id)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET /characters/%s status = %d, want 404", id, rec.Code)
		}
	}
}

func TestCharacterDetailWithoutCampaign(t *testing.T) {
	rec := get(server.New(server.Config{}), "/characters/id-1")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Character not found") {
		t.Error("404 body missing character error")
	}
}

func TestNoExternalAssets(t *testing.T) {
	s := server.New(server.Config{})

	body := get(s, "/campaign").Body.String()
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
		"/static/js/prism-core.min.js",
		"/static/js/prism-markup.min.js",
		"/static/js/PRISM-LICENSE.txt",
		"/static/js/PRISM_VERSION",
		"/static/css/tokens.css",
		"/static/css/app.css",
		"/static/css/prism.css",
		"/static/js/app.js",
		"/static/images/logo.svg",
		"/static/favicon.svg",
	} {
		if rec := get(s, path); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rec.Code)
		}
	}

	for _, path := range []string{
		"/static/js/character-filter.js",
		"/static/js/character-sort.js",
		"/static/js/character-filename.js",
	} {
		if rec := get(s, path); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 after bundling", path, rec.Code)
		}
	}

	version := strings.TrimSpace(get(s, "/static/js/HTMX_VERSION").Body.String())
	if version == "" || strings.Count(version, ".") != 2 {
		t.Fatalf("HTMX_VERSION = %q, want x.y.z", version)
	}

	license := get(s, "/static/js/HTMX-LICENSE.txt").Body.String()
	for _, want := range []string{version, "Zero-Clause BSD"} {
		if !strings.Contains(license, want) {
			t.Errorf("htmx license missing %q", want)
		}
	}

	prismVersion := strings.TrimSpace(get(s, "/static/js/PRISM_VERSION").Body.String())
	if prismVersion == "" || strings.Count(prismVersion, ".") != 2 {
		t.Fatalf("PRISM_VERSION = %q, want x.y.z", prismVersion)
	}

	prismLicense := get(s, "/static/js/PRISM-LICENSE.txt").Body.String()
	for _, want := range []string{"MIT LICENSE", "Lea Verou"} {
		if !strings.Contains(prismLicense, want) {
			t.Errorf("Prism license missing %q", want)
		}
	}

	if !strings.Contains(get(s, "/static/images/logo.svg").Body.String(), "EXTRACTOR") {
		t.Error("logo does not match the docs-site wordmark")
	}
}
