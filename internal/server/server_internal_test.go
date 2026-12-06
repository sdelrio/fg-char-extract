package server

import (
	"context"
	"net"
	"net/http"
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
	ln, err := (Config{Addr: "127.0.0.1:0"}).listen()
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

	ln, err := (Config{StartPort: first, EndPort: first + 5}).listen()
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

	_, err := (Config{StartPort: port, EndPort: port}).listen()
	if err == nil {
		t.Fatal("listen() succeeded, want all-busy error")
	}
	if !strings.Contains(err.Error(), "--addr") {
		t.Errorf("listen() error = %v, want --addr guidance", err)
	}
}

func TestListenExplicitBusy(t *testing.T) {
	busy := listenOnFreePort(t)

	_, err := (Config{Addr: busy.Addr().String()}).listen()
	if err == nil {
		t.Fatal("listen() succeeded on a busy address")
	}
}

func TestHTTPServerTimeouts(t *testing.T) {
	srv := newHTTPServer(New(Config{}))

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

func TestServeBadFileBeforeListen(t *testing.T) {
	busy := listenOnFreePort(t)
	err := Serve(context.Background(), Config{
		Addr:         busy.Addr().String(),
		CampaignFile: filepath.Join(t.TempDir(), "missing.xml"),
	})

	if err == nil {
		t.Fatal("Serve() succeeded for a missing campaign file")
	}
	if !strings.Contains(err.Error(), "opening") {
		t.Errorf("Serve() error = %v, want parse error before bind", err)
	}
}

func TestServeGracefulShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}

	srv := newHTTPServer(New(Config{}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serveHTTP(ctx, srv, ln) }()

	waitForServer(t, "http://"+ln.Addr().String()+"/")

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

func TestStartupAuth(t *testing.T) {
	loopback := fakeListener{addr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8080}}
	s := New(Config{})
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
	s = New(Config{})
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
