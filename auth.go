package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	tokenBytes      = 32
	tokenCookieName = "fgce_token"

	contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; " +
		"style-src 'self'; script-src 'self'; connect-src 'self'; " +
		"frame-ancestors 'none'"
)

// generateToken returns a 32-byte, base64url-encoded bearer token.
func generateToken() (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating auth token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// tokensEqual compares two tokens in constant time.
func tokensEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// authenticatedURL adds the startup token to a listening URL.
func authenticatedURL(base, token string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base + "?token=" + url.QueryEscape(token)
	}
	query := u.Query()
	query.Set("token", token)
	u.RawQuery = query.Encode()
	return u.String()
}

// setSecurityHeaders applies the headers required by SPEC §4.8 to every
// response, including static files and errors. Referrer-Policy is same-origin,
// not no-referrer: no-referrer makes Chrome send Origin: null on native form
// POSTs, which breaks the loader and ZIP download (see D-31).
func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
}

// sameOriginRequest reports whether an unsafe request may proceed. Requests
// without Origin (non-browser clients, tests) are allowed; cross-site requests
// and Origin values that do not match the request host/scheme are rejected.
// A literal Origin: null is accepted only when the browser also reports
// Sec-Fetch-Site: same-origin, which is how Chrome labels native form POSTs
// from a document with a restrictive Referrer-Policy.
func sameOriginRequest(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return true
	}

	fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
	if strings.EqualFold(fetchSite, "cross-site") {
		return false
	}

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if strings.EqualFold(origin, "null") {
		return strings.EqualFold(fetchSite, "same-origin")
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	if !strings.EqualFold(parsed.Host, r.Host) {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return strings.EqualFold(parsed.Scheme, scheme)
}

// authorize enforces token auth when the server has one. A valid query token
// sets the session cookie and redirects to the clean URL; otherwise a valid
// cookie authorizes the request. It reports false when it wrote a response.
func (s *server) authorize(w http.ResponseWriter, r *http.Request) bool {
	token := s.Token()
	if token == "" {
		return true
	}

	queryToken := r.URL.Query().Get("token")
	if queryToken != "" && tokensEqual(queryToken, token) {
		http.SetCookie(w, &http.Cookie{
			Name:     tokenCookieName,
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		target := *r.URL
		query := target.Query()
		query.Del("token")
		target.RawQuery = query.Encode()
		if target.Path == "" {
			target.Path = "/"
		}
		http.Redirect(w, r, target.String(), http.StatusSeeOther)
		return false
	}

	if cookie, err := r.Cookie(tokenCookieName); err == nil &&
		tokensEqual(cookie.Value, token) {
		return true
	}

	renderUnauthorized(w)
	return false
}

// renderUnauthorized writes the minimal, self-contained 401 page.
func renderUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Unauthorized · FG Character Extractor</title>
</head>
<body>
<main>
<h1>Unauthorized</h1>
<p>This server requires the token printed at startup. Open the authenticated URL from the server log.</p>
</main>
</body>
</html>
`)
}
