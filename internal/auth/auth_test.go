package auth_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/auth"
)

const wantCSP = "default-src 'self'; img-src 'self' data:; style-src 'self'; " +
	"script-src 'self'; connect-src 'self'; frame-ancestors 'none'"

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

func TestGenerateToken(t *testing.T) {
	t.Parallel()

	token, err := auth.GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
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

	other, err := auth.GenerateToken()
	if err != nil {
		t.Fatalf("second GenerateToken() failed: %v", err)
	}
	if token == other {
		t.Error("GenerateToken() returned the same token twice")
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
			t.Parallel()
			if got := auth.TokensEqual(tt.a, tt.b); got != tt.want {
				t.Errorf("TokensEqual(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestAuthenticatedURL(t *testing.T) {
	t.Parallel()

	got := auth.AuthenticatedURL("http://192.0.2.10:8080/", "abc")
	want := "http://192.0.2.10:8080/?token=abc"
	if got != want {
		t.Errorf("AuthenticatedURL() = %q, want %q", got, want)
	}
}

func TestAuthorize(t *testing.T) {
	const token = "secret-token"

	tests := []struct {
		name      string
		token     string
		prepare   func(*http.Request)
		wantAllow bool
		wantCode  int
	}{
		{
			name:      "empty token disables auth",
			prepare:   func(*http.Request) {},
			wantAllow: true,
		},
		{
			name:     "missing credentials render 401",
			token:    token,
			prepare:  func(*http.Request) {},
			wantCode: http.StatusUnauthorized,
		},
		{
			name:  "wrong cookie renders 401",
			token: token,
			prepare: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "fgce_token", Value: "tampered"})
			},
			wantCode: http.StatusUnauthorized,
		},
		{
			name:  "valid query token sets cookie and redirects",
			token: token,
			prepare: func(r *http.Request) {
				r.URL.RawQuery = "token=" + token
			},
			wantCode: http.StatusSeeOther,
		},
		{
			name:  "valid cookie authorizes",
			token: token,
			prepare: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: "fgce_token", Value: token})
			},
			wantAllow: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			tt.prepare(req)
			rec := httptest.NewRecorder()

			if got := auth.Authorize(rec, req, tt.token); got != tt.wantAllow {
				t.Fatalf("Authorize() = %v, want %v", got, tt.wantAllow)
			}
			if tt.wantAllow {
				if rec.Body.Len() != 0 || rec.Code != http.StatusOK {
					t.Errorf("allowed request wrote a response: status %d, body %q", rec.Code, rec.Body.String())
				}
				return
			}
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if tt.wantCode == http.StatusSeeOther {
				cookies := rec.Result().Cookies()
				if len(cookies) != 1 || cookies[0].Value != token || !cookies[0].HttpOnly ||
					cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Path != "/" {
					t.Errorf("redirect cookies = %+v, want one HttpOnly SameSite=Strict token cookie", cookies)
				}
				if got := rec.Header().Get("Location"); got != "/" {
					t.Errorf("Location = %q, want /", got)
				}
			}
		})
	}
}

func TestAuthorizeRedirectStaysSameOrigin(t *testing.T) {
	const token = "secret-token"

	tests := []struct {
		name   string
		target string
		want   string
	}{
		{
			name:   "plain path and query",
			target: "/browse?path=%2Ftmp&token=" + token,
			want:   "/browse?path=%2Ftmp",
		},
		{
			name:   "protocol-relative path",
			target: "/%2F%2Fevil.example?token=" + token,
			want:   "/evil.example",
		},
		{
			name:   "absolute-form request",
			target: "http://evil.example/browse?token=" + token,
			want:   "/browse",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			rec := httptest.NewRecorder()

			if auth.Authorize(rec, req, token) {
				t.Fatal("Authorize() allowed a request with only a query token")
			}
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
			}
			if got := rec.Header().Get("Location"); got != tt.want {
				t.Errorf("Location = %q, want %q", got, tt.want)
			}
		})
	}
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
			t.Parallel()
			req := httptest.NewRequest(tt.method, "http://example.com/", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.fetSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.fetSite)
			}
			if got := auth.SameOriginRequest(req); got != tt.want {
				t.Errorf("SameOriginRequest() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSetSecurityHeaders(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	auth.SetSecurityHeaders(rec)

	assertSecurityHeaders(t, rec)
}

func TestRenderUnauthorized(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	auth.RenderUnauthorized(rec)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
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
}
