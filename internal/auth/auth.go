// Package auth implements the request security rules of SPEC §4.8: the
// optional non-loopback bearer token, the same-origin check for unsafe
// methods, the security headers, and the 401 page.
package auth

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

// GenerateToken returns a 32-byte, base64url-encoded bearer token.
func GenerateToken() (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generating auth token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// TokensEqual compares two tokens in constant time.
func TokensEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// AuthenticatedURL adds the startup token to a listening URL.
func AuthenticatedURL(base, token string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base + "?token=" + url.QueryEscape(token)
	}
	query := u.Query()
	query.Set("token", token)
	u.RawQuery = query.Encode()
	return u.String()
}

// SetSecurityHeaders applies the headers required by SPEC §4.8 to every
// response, including static files and errors. Referrer-Policy is same-origin,
// not no-referrer: no-referrer makes Chrome send Origin: null on native form
// POSTs, which breaks the loader and ZIP download (see D-31).
func SetSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
}

// SameOriginRequest reports whether an unsafe request may proceed. Requests
// without Origin (non-browser clients, tests) are allowed; cross-site requests
// and Origin values that do not match the request host/scheme are rejected.
// A literal Origin: null is accepted only when the browser also reports
// Sec-Fetch-Site: same-origin, which is how Chrome labels native form POSTs
// from a document with a restrictive Referrer-Policy.
func SameOriginRequest(r *http.Request) bool {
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

// redirectTarget returns a same-origin relative URL that keeps the path and
// the other query parameters but drops the token. It never copies a scheme or
// host from u, so absolute-form requests cannot cause an open redirect.
func redirectTarget(u *url.URL) string {
	path := strings.ReplaceAll(u.Path, `\`, "/")
	path = "/" + strings.TrimLeft(path, "/")

	segments := strings.Split(path, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	target := strings.Join(segments, "/")

	query := u.Query()
	query.Del("token")
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}
	return target
}

// Authorize enforces token auth when token is not empty; an empty token
// disables auth for loopback binds. A valid query token sets the session
// cookie and redirects to the clean URL; otherwise a valid cookie authorizes
// the request. It reports false when it wrote a response.
func Authorize(w http.ResponseWriter, r *http.Request, token string) bool {
	if token == "" {
		return true
	}

	queryToken := r.URL.Query().Get("token")
	if queryToken != "" && TokensEqual(queryToken, token) {
		// Secure is omitted because the server is HTTP-only; setting it would
		// stop browsers from storing the cookie on non-loopback LAN binds.
		http.SetCookie(w, &http.Cookie{ // #nosec G124 -- HTTP-only server
			Name:     tokenCookieName,
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		target := redirectTarget(r.URL)
		// The target is a relative same-origin path; taint analysis cannot
		// see through the path-segment escaping helper.
		http.Redirect(w, r, target, http.StatusSeeOther) // #nosec G710 -- relative target
		return false
	}

	if cookie, err := r.Cookie(tokenCookieName); err == nil &&
		TokensEqual(cookie.Value, token) {
		return true
	}

	RenderUnauthorized(w)
	return false
}

// RenderUnauthorized writes the minimal, self-contained 401 page.
func RenderUnauthorized(w http.ResponseWriter) {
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
