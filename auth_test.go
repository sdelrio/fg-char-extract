package main

import (
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const wantCSP = "default-src 'self'; img-src 'self' data:; style-src 'self'; " +
	"script-src 'self'; connect-src 'self'; frame-ancestors 'none'"

// tokenServer returns a server that requires token authentication.
func tokenServer(t *testing.T) (*server, string) {
	t.Helper()

	token, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken() failed: %v", err)
	}
	s := newServer(false)
	s.SetToken(token)
	return s, token
}

func TestGenerateToken(t *testing.T) {
	token, err := generateToken()
	if err != nil {
		t.Fatalf("generateToken() failed: %v", err)
	}
	if len(token) != 43 {
		t.Errorf("token length = %d, want 43 (32 bytes base64url)", len(token))
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	if len(decoded) != 32 {
		t.Errorf("decoded token length = %d, want 32 bytes", len(decoded))
	}

	other, err := generateToken()
	if err != nil {
		t.Fatalf("second generateToken() failed: %v", err)
	}
	if token == other {
		t.Error("generateToken() returned the same token twice")
	}
}

func TestTokensEqual(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		want bool
	}{
		{name: "same", a: "abc123", b: "abc123", want: true},
		{name: "different", a: "abc123", b: "abc124", want: false},
		{name: "different length", a: "abc", b: "abcd", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tokensEqual(tt.a, tt.b); got != tt.want {
				t.Errorf("tokensEqual(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestAuthenticatedURL(t *testing.T) {
	got := authenticatedURL("http://192.0.2.10:8080/", "abc")
	want := "http://192.0.2.10:8080/?token=abc"
	if got != want {
		t.Errorf("authenticatedURL() = %q, want %q", got, want)
	}
}

func TestTokenAuth(t *testing.T) {
	s, token := tokenServer(t)

	t.Run("missing token is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("Content-Type = %q, want text/html", ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", cc)
		}
		if !strings.Contains(rec.Body.String(), "Unauthorized") {
			t.Error("401 body missing unauthorized message")
		}
		if strings.Contains(rec.Body.String(), token) {
			t.Error("401 body leaked the token")
		}
		assertSecurityHeaders(t, rec)
	})

	t.Run("static assets require the token", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/css/app.css", nil))

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("valid query token sets cookie and redirects cleanly", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?token="+token, nil))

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
		if cookie.Name != tokenCookieName {
			t.Errorf("cookie name = %q, want %q", cookie.Name, tokenCookieName)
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
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(
			http.MethodGet, "/browse?path=%2Ftmp&token="+token, nil))

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", rec.Code)
		}
		if got := rec.Header().Get("Location"); got != "/browse?path=%2Ftmp" {
			t.Errorf("Location = %q, want %q", got, "/browse?path=%2Ftmp")
		}
	})

	t.Run("valid cookie authorizes requests", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: tokenCookieName, Value: token})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("tampered cookie is rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: tokenCookieName, Value: token + "x"})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("invalid query token is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?token=wrong", nil))

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Error("invalid token set a cookie")
		}
	})
}

func TestLoopbackNoToken(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestCSRFOrigin(t *testing.T) {
	const form = "path=tests%2Fdb.xml"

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
		s := newServer(false)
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
		newServer(false).ServeHTTP(rec, newPost("https://example.com", ""))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("Sec-Fetch-Site cross-site is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newServer(false).ServeHTTP(rec, newPost("", "cross-site"))

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("same-origin POST is allowed", func(t *testing.T) {
		s := newServer(false)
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
		newServer(false).ServeHTTP(rec, newPost("", ""))

		if rec.Code != http.StatusSeeOther {
			t.Fatalf("status = %d, want 303", rec.Code)
		}
	})

	t.Run("cross-site GET is not a state change", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
		req.Header.Set("Origin", "http://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		rec := httptest.NewRecorder()
		newServer(false).ServeHTTP(rec, req)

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
		s := newServer(false)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, newNativeForm("/campaign", url.Values{"path": {"tests/db.xml"}}))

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
		form := url.Values{"path": {"tests/db.xml"}}
		req := httptest.NewRequest(http.MethodPost, "/campaign",
			strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "null")
		rec := httptest.NewRecorder()
		newServer(false).ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})
}

func TestSameOriginRequest(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		origin  string
		fetSite string
		want    bool
	}{
		{name: "get without origin", method: http.MethodGet, want: true},
		{name: "post without origin", method: http.MethodPost, want: true},
		{name: "post same origin", method: http.MethodPost, origin: "http://example.com", want: true},
		{name: "post other origin", method: http.MethodPost, origin: "http://evil.example", want: false},
		{name: "post null origin", method: http.MethodPost, origin: "null", want: false},
		{name: "post null origin same-origin header", method: http.MethodPost, origin: "null", fetSite: "same-origin", want: true},
		{name: "post null origin same-site header", method: http.MethodPost, origin: "null", fetSite: "same-site", want: false},
		{name: "post null origin cross-site header", method: http.MethodPost, origin: "null", fetSite: "cross-site", want: false},
		{name: "post cross-site header", method: http.MethodPost, fetSite: "cross-site", want: false},
		{name: "post same-site header", method: http.MethodPost, fetSite: "same-site", want: true},
		{name: "put other origin", method: http.MethodPut, origin: "http://evil.example", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "http://example.com/", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.fetSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.fetSite)
			}
			if got := sameOriginRequest(req); got != tt.want {
				t.Errorf("sameOriginRequest() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStartupAuth(t *testing.T) {
	loopback := fakeListener{addr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}}
	s := newServer(false)
	url, err := configureAuth(s, loopback)
	if err != nil {
		t.Fatalf("configureAuth(loopback) failed: %v", err)
	}
	if s.Token() != "" {
		t.Error("loopback listener enabled token auth")
	}
	if strings.Contains(url, "token=") {
		t.Errorf("loopback URL contains a token: %q", url)
	}

	external := fakeListener{addr: &net.TCPAddr{IP: net.ParseIP("192.0.2.10"), Port: 8080}}
	s = newServer(false)
	url, err = configureAuth(s, external)
	if err != nil {
		t.Fatalf("configureAuth(non-loopback) failed: %v", err)
	}
	token := s.Token()
	if token == "" {
		t.Fatal("non-loopback listener did not enable token auth")
	}
	if !strings.Contains(url, "?token="+token) {
		t.Errorf("non-loopback URL = %q, want token query", url)
	}
}

type fakeListener struct {
	addr net.Addr
}

func (f fakeListener) Accept() (net.Conn, error) { return nil, http.ErrServerClosed }
func (f fakeListener) Close() error              { return nil }
func (f fakeListener) Addr() net.Addr            { return f.addr }

func TestSecurityHeaders(t *testing.T) {
	s, token := tokenServer(t)
	authorized := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: tokenCookieName, Value: token})
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec
	}

	for _, tt := range []struct {
		name string
		rec  *httptest.ResponseRecorder
	}{
		{name: "page", rec: authorized("/")},
		{name: "static", rec: authorized("/static/css/app.css")},
		{name: "404", rec: authorized("/missing")},
		{name: "401", rec: httptest.NewRecorder()},
	} {
		if tt.name == "401" {
			s.ServeHTTP(tt.rec, httptest.NewRequest(http.MethodGet, "/", nil))
		}
		t.Run(tt.name, func(t *testing.T) {
			assertSecurityHeaders(t, tt.rec)
		})
	}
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

func TestNoInlineStyles(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	body := rec.Body.String()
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
	workDir := t.TempDir()
	if _, err := resolveDir("bad\x00dir", workDir); err == nil {
		t.Error("resolveDir() accepted a NUL byte")
	}

	s := loadedServer(t, "tests/db.xml")

	t.Run("browse", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newServer(false).ServeHTTP(rec, httptest.NewRequest(
			http.MethodGet, "/browse?path="+url.QueryEscape("bad\x00dir"), nil))

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/save-dialog?"+url.Values{
		"dir": {"bad\x00dir"},
		"id":  {"id-00001"},
	}.Encode(), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("save dialog NUL path status = %d, want 400", rec.Code)
	}

	rec = postForm(t, newServer(false), "/campaign", url.Values{"path": {"bad\x00.xml"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("campaign NUL path status = %d, want 400", rec.Code)
	}
}
