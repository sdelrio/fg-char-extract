package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// listenOnFreePort returns a listener holding an occupied loopback port.
func listenOnFreePort(t *testing.T) net.Listener {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln
}

func portOf(t *testing.T, ln net.Listener) int {
	t.Helper()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestListenExplicit(t *testing.T) {
	ln, err := (serverConfig{Addr: "127.0.0.1:0"}).listen()
	if err != nil {
		t.Fatalf("listen() failed: %v", err)
	}
	defer ln.Close()

	if port := portOf(t, ln); port == 0 {
		t.Errorf("port = 0, want an assigned ephemeral port")
	}
	if got := listenURL(ln); !strings.HasPrefix(got, "http://127.0.0.1:") {
		t.Errorf("listenURL() = %q, want loopback URL", got)
	}
}

func TestListenScansRange(t *testing.T) {
	busy := listenOnFreePort(t)
	first := portOf(t, busy)

	ln, err := (serverConfig{StartPort: first, EndPort: first + 5}).listen()
	if err != nil {
		t.Fatalf("listen() failed: %v", err)
	}
	defer ln.Close()

	got := portOf(t, ln)
	if got == first {
		t.Errorf("listen() bound occupied port %d", first)
	}
	if got < first || got > first+5 {
		t.Errorf("listen() bound port %d, want within %d-%d", got, first, first+5)
	}
}

func TestListenAllBusy(t *testing.T) {
	busy := listenOnFreePort(t)
	port := portOf(t, busy)

	_, err := (serverConfig{StartPort: port, EndPort: port}).listen()
	if err == nil {
		t.Fatal("listen() succeeded, want all-busy error")
	}
	if !strings.Contains(err.Error(), "--addr") {
		t.Errorf("listen() error = %v, want --addr guidance", err)
	}
}

func TestListenExplicitBusy(t *testing.T) {
	busy := listenOnFreePort(t)

	_, err := (serverConfig{Addr: busy.Addr().String()}).listen()
	if err == nil {
		t.Fatal("listen() succeeded on a busy address")
	}
}

func TestLoadCampaign(t *testing.T) {
	campaign, err := loadCampaign("tests/db.xml")
	if err != nil {
		t.Fatalf("loadCampaign() failed: %v", err)
	}

	abs, err := filepath.Abs("tests/db.xml")
	if err != nil {
		t.Fatalf("filepath.Abs() failed: %v", err)
	}
	if campaign.Path != abs {
		t.Errorf("Path = %q, want absolute %q", campaign.Path, abs)
	}
	if len(campaign.Characters) != 1 {
		t.Fatalf("len(Characters) = %d, want 1", len(campaign.Characters))
	}
	if got := campaign.Characters[0].ID; got != "id-00001" {
		t.Errorf("Characters[0].ID = %q, want id-00001", got)
	}
}

func TestLoadCampaignDuplicateID(t *testing.T) {
	path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name></id-1>
		<id-1><name>Bob</name></id-1>
	</charsheet></root>`)

	_, err := loadCampaign(path)
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("loadCampaign() error = %v, want duplicate ID error", err)
	}
}

func TestLoadCampaignMissingFile(t *testing.T) {
	_, err := loadCampaign(filepath.Join(t.TempDir(), "missing.xml"))
	if err == nil {
		t.Fatal("loadCampaign() succeeded for a missing file")
	}
}

func TestHTTPServerTimeouts(t *testing.T) {
	srv := newHTTPServer(newServer(false))

	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %v, want 15s", srv.ReadTimeout)
	}
	if srv.WriteTimeout != 30*time.Second {
		t.Errorf("WriteTimeout = %v, want 30s", srv.WriteTimeout)
	}
	if srv.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %v, want 60s", srv.IdleTimeout)
	}
}

func TestRouterIndexEmpty(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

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
	for _, want := range []string{"FG Character Extractor", "No campaign loaded"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestRouterIndexLoaded(t *testing.T) {
	s := newServer(false)
	s.SetCampaign(&Campaign{
		Path:       "/tmp/campaign/db.xml",
		Characters: []Character{{ID: "id-1", Name: "Alice"}},
	})

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "/tmp/campaign/db.xml") {
		t.Errorf("body missing campaign path")
	}
	if !strings.Contains(body, "1 character") {
		t.Errorf("body missing character count")
	}
}

func TestServerShowsVersion(t *testing.T) {
	s := newServer(false)
	s.SetVersion("v9.9.9")

	for _, target := range []string{"/", "/browse", "/missing"} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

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
			rec := httptest.NewRecorder()
			newServer(tt.dev).ServeHTTP(
				rec, httptest.NewRequest(http.MethodGet, "/static/css/app.css", nil))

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

func TestRouterStaticMissing(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(
		rec, httptest.NewRequest(http.MethodGet, "/static/css/missing.css", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestRouterNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
}

func TestRouterMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	newServer(false).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

func TestServeBadFileBeforeListen(t *testing.T) {
	busy := listenOnFreePort(t)
	err := serveServer(context.Background(), serverConfig{
		Addr:         busy.Addr().String(),
		CampaignFile: filepath.Join(t.TempDir(), "missing.xml"),
	})

	if err == nil {
		t.Fatal("serveServer() succeeded for a missing campaign file")
	}
	if !strings.Contains(err.Error(), "opening") {
		t.Errorf("serveServer() error = %v, want parse error before bind", err)
	}
}

func TestServeGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}

	srv := newHTTPServer(newServer(false))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serveHTTP(ctx, srv, ln) }()

	url := "http://" + ln.Addr().String() + "/"
	waitForServer(t, url)

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveHTTP() failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown took longer than 5 seconds")
	}
}

func waitForServer(t *testing.T, url string) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for {
		resp, err := http.Get(url)
		if err == nil {
			resp.Body.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not become ready: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
