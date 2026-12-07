package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/server"
)

func TestTokenAuth(t *testing.T) {
	s, token := tokenServer(t)

	t.Run("missing token is rejected", func(t *testing.T) {
		for _, target := range []string{"/", "/campaign", "/load", "/browse?path=%2Ftmp", "/output-dialog"} {
			rec := get(s, target)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("GET %s status = %d, want 401", target, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Errorf("Content-Type = %q, want text/html", ct)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}
			if !strings.Contains(rec.Body.String(), "Unauthorized") {
				t.Errorf("401 body for %s missing unauthorized message", target)
			}
			if strings.Contains(rec.Body.String(), token) {
				t.Errorf("401 body for %s leaked the token", target)
			}
			assertSecurityHeaders(t, rec)
		}

		rec := postForm(t, s, "/campaign", url.Values{
			"path":    {fixturePath},
			"replace": {"1"},
		})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("POST /campaign status = %d, want 401", rec.Code)
		}

		rec = postForm(t, s, "/filenames", url.Values{"pattern": {"{name}"}})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("POST /filenames status = %d, want 401", rec.Code)
		}
	})

	t.Run("static assets require the token", func(t *testing.T) {
		if rec := get(s, "/static/css/app.css"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("valid query token sets cookie and redirects cleanly", func(t *testing.T) {
		rec := get(s, "/?token="+token)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Location"); got != "/" {
			t.Errorf("Location = %q, want /", got)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("cookies = %d, want 1", len(cookies))
		}
		cookie := cookies[0]
		if cookie.Name != "fgce_token" {
			t.Errorf("cookie name = %q, want fgce_token", cookie.Name)
		}
		if cookie.Value != token {
			t.Errorf("cookie value = %q, want the auth token", cookie.Value)
		}
		if !cookie.HttpOnly {
			t.Error("cookie is not HttpOnly")
		}
		if cookie.SameSite != http.SameSiteStrictMode {
			t.Errorf("cookie SameSite = %v, want Strict", cookie.SameSite)
		}
		if cookie.Path != "/" {
			t.Errorf("cookie Path = %q, want /", cookie.Path)
		}
	})

	t.Run("query token redirect keeps other parameters", func(t *testing.T) {
		rec := get(s, "/browse?path=%2Ftmp&token="+token)

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", rec.Code)
		}
		if got := rec.Header().Get("Location"); got != "/browse?path=%2Ftmp" {
			t.Errorf("Location = %q, want %q", got, "/browse?path=%2Ftmp")
		}
	})

	t.Run("valid cookie authorizes requests", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/campaign", nil)
		req.AddCookie(&http.Cookie{Name: "fgce_token", Value: token})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("tampered cookie is rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: "fgce_token", Value: token + "x"})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("invalid query token is rejected", func(t *testing.T) {
		rec := get(s, "/?token=wrong")

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Error("invalid token set a cookie")
		}
	})
}

func TestLoopbackNoToken(t *testing.T) {
	if rec := get(server.New(server.Config{}), "/campaign"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestCSRFOrigin(t *testing.T) {
	// The loader resolves the path relative to the test's working directory.
	form := url.Values{"path": {fixturePath}}.Encode()

	newPost := func(origin, fetchSite string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://example.com/campaign",
			strings.NewReader(form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", fetchSite)
		}
		return req
	}

	t.Run("cross-origin Origin is rejected", func(t *testing.T) {
		s := server.New(server.Config{})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, newPost("http://evil.example", ""))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Cross-origin") {
			t.Errorf("403 body missing cross-origin explanation: %s", rec.Body.String())
		}
		if s.Campaign() != nil {
			t.Error("cross-origin request changed campaign state")
		}
	})

	t.Run("scheme mismatch is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		server.New(server.Config{}).ServeHTTP(rec, newPost("https://example.com", ""))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("Sec-Fetch-Site cross-site is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		server.New(server.Config{}).ServeHTTP(rec, newPost("", "cross-site"))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("same-origin POST is allowed", func(t *testing.T) {
		s := server.New(server.Config{})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, newPost("http://example.com", "same-origin"))

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
		}
		if s.Campaign() == nil {
			t.Error("same-origin request did not load the campaign")
		}
	})

	t.Run("missing Origin is allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		server.New(server.Config{}).ServeHTTP(rec, newPost("", ""))

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", rec.Code)
		}
	})

	t.Run("cross-site GET is not a state change", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.com/campaign", nil)
		req.Header.Set("Origin", "http://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		server.New(server.Config{}).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})
}

// TestNativeFormPostOriginNull reproduces the browser behavior behind issue
// #30: a document served under `Referrer-Policy: no-referrer` sends
// `Origin: null` on native form POSTs while still marking them
// `Sec-Fetch-Site: same-origin`. Native forms must keep working end to end.
func TestNativeFormPostOriginNull(t *testing.T) {
	newNativeForm := func(target string, form url.Values) *http.Request {
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "null")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		return req
	}

	t.Run("loader load succeeds", func(t *testing.T) {
		s := server.New(server.Config{})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, newNativeForm("/campaign", url.Values{"path": {fixturePath}}))

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
		}
		if s.Campaign() == nil {
			t.Error("native form load did not load the campaign")
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
			t.Errorf("Referrer-Policy = %q, want same-origin", got)
		}
	})

	t.Run("download zip succeeds", func(t *testing.T) {
		s := loadedServer(t, twoCharacterFixture(t))
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, newNativeForm("/download", url.Values{
			"id":        {"id-a", "id-b"},
			"file_id-a": {"alice.xml"},
			"file_id-b": {"bob.xml"},
		}))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
			t.Errorf("Content-Type = %q, want application/zip", ct)
		}
		if !strings.HasPrefix(rec.Body.String(), "PK") {
			t.Error("response is not a ZIP archive")
		}
	})

	t.Run("no-js extract succeeds", func(t *testing.T) {
		s := loadedServer(t, twoCharacterFixture(t))
		out := t.TempDir()
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, newNativeForm("/extract", url.Values{
			"all":       {"1"},
			"out":       {out},
			"file_id-a": {"alice.xml"},
			"file_id-b": {"bob.xml"},
		}))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
		}
		for _, name := range []string{"alice.xml", "bob.xml"} {
			if _, err := os.Stat(filepath.Join(out, name)); err != nil {
				t.Errorf("missing extracted file %s: %v", name, err)
			}
		}
	})

	t.Run("null origin without same-origin signal is rejected", func(t *testing.T) {
		form := url.Values{"path": {fixturePath}}
		req := httptest.NewRequest(http.MethodPost, "/campaign",
			strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "null")
		rec := httptest.NewRecorder()
		server.New(server.Config{}).ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})
}

func TestSecurityHeaders(t *testing.T) {
	s, token := tokenServer(t)
	authorized := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: "fgce_token", Value: token})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec
	}

	tests := []struct {
		name string
		rec  *httptest.ResponseRecorder
	}{
		{name: "page", rec: authorized("/")},
		{name: "static", rec: authorized("/static/css/app.css")},
		{name: "404", rec: authorized("/missing")},
		{name: "401", rec: get(s, "/")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertSecurityHeaders(t, tt.rec)
		})
	}
}

func TestNoInlineStyles(t *testing.T) {
	body := get(server.New(server.Config{}), "/campaign").Body.String()

	if strings.Contains(body, "style=") || strings.Contains(body, "<style") {
		t.Error("page contains inline styles; CSP allows style-src 'self' only")
	}
	if !strings.Contains(body, `name="htmx-config"`) {
		t.Error("page missing htmx config meta")
	}
	if !strings.Contains(body, "includeIndicatorCSS") {
		t.Error("htmx config does not disable indicator CSS")
	}
}

func TestPathValidation(t *testing.T) {
	s := loadedServer(t, fixturePath)

	t.Run("browse", func(t *testing.T) {
		rec := get(server.New(server.Config{}), "/browse?path="+url.QueryEscape("bad\x00dir"))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	rec := get(s, "/save-dialog?"+url.Values{
		"dir": {"bad\x00dir"},
		"id":  {"id-00001"},
	}.Encode())
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("save dialog NUL path status = %d, want 400", rec.Code)
	}

	rec = postForm(t, server.New(server.Config{}), "/campaign", url.Values{"path": {"bad\x00.xml"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("campaign NUL path status = %d, want 400", rec.Code)
	}
}
