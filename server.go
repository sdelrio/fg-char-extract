package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/sdelrio/fg-char-extract/web/views"
)

const (
	defaultStartPort = 8080
	defaultEndPort   = 9090
	shutdownTimeout  = 5 * time.Second
)

// Campaign is the one-time campaign state loaded by the server. It is
// populated before listening when a CLI filename is supplied and will be
// populated by POST /campaign once the loader lands in Phase 3.
type Campaign struct {
	Path       string
	Characters []Character
}

// serverConfig controls listener selection and startup state.
type serverConfig struct {
	Addr         string
	StartPort    int
	EndPort      int
	CampaignFile string
	Dev          bool
}

// server is the HTTP handler skeleton: campaign state plus the static tree.
type server struct {
	mu       sync.RWMutex
	campaign *Campaign
	static   http.Handler
	mux      *http.ServeMux
}

func newServer(dev bool) *server {
	s := &server{static: staticHandler(staticFS, dev)}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", s.static)
	mux.Handle("GET /", http.HandlerFunc(s.handleIndex))
	s.mux = mux
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// SetCampaign replaces the campaign state. The server never reloads after a
// successful load; the hook exists for startup and for Phase 3's loader.
func (s *server) SetCampaign(c *Campaign) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.campaign = c
}

// Campaign returns the current campaign, or nil when none is loaded.
func (s *server) Campaign() *Campaign {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.campaign
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		renderHTML(w, r, http.StatusNotFound, views.Layout(views.PageData{
			Title:   "Page not found",
			Message: "The requested page does not exist.",
		}))
		return
	}

	data := views.PageData{Title: "Character Sheets"}
	if c := s.Campaign(); c != nil {
		data.CampaignPath = c.Path
		data.CharacterCount = len(c.Characters)
	}
	renderHTML(w, r, http.StatusOK, views.Layout(data))
}

// renderHTML writes an HTML response with the dynamic cache policy.
func renderHTML(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "HX-Request")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("Rendering view", "error", err)
	}
}

//go:embed web/static
var embeddedStatic embed.FS

var staticFS = mustSubFS(embeddedStatic, "web/static")

func mustSubFS(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(fmt.Sprintf("embedding %s: %v", dir, err))
	}
	return sub
}

// staticHandler serves embedded assets with the cache policy from SPEC §4.6.
func staticHandler(fsys fs.FS, dev bool) http.Handler {
	files := http.FileServer(http.FS(fsys))
	cacheControl := "public, max-age=86400"
	if dev {
		cacheControl = "no-cache"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControl)
		http.StripPrefix("/static/", files).ServeHTTP(w, r)
	})
}

// loadCampaign parses filename into an in-memory campaign and rejects
// duplicate character IDs.
func loadCampaign(filename string) (*Campaign, error) {
	abs, err := filepath.Abs(filename)
	if err != nil {
		return nil, fmt.Errorf("resolving %s: %w", filename, err)
	}

	var characters []Character
	seen := make(map[string]struct{})
	err = parse(abs, func(c *Character) error {
		if _, ok := seen[c.ID]; ok {
			return fmt.Errorf("duplicate character ID %q", c.ID)
		}
		seen[c.ID] = struct{}{}
		characters = append(characters, *c)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("loading campaign %s: %w", abs, err)
	}

	return &Campaign{Path: abs, Characters: characters}, nil
}

// listen binds the explicit address, or scans the configured loopback range.
func (cfg serverConfig) listen() (net.Listener, error) {
	if cfg.Addr != "" {
		ln, err := net.Listen("tcp", cfg.Addr)
		if err != nil {
			return nil, fmt.Errorf("listening on %s: %w", cfg.Addr, err)
		}
		return ln, nil
	}

	start, end := cfg.portRange()
	var lastErr error
	for port := start; port <= end; port++ {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		lastErr = err
	}

	return nil, fmt.Errorf(
		"no free port in 127.0.0.1:%d-%d; pass --addr with a free port: %w",
		start, end, lastErr)
}

func (cfg serverConfig) portRange() (start, end int) {
	start, end = cfg.StartPort, cfg.EndPort
	if start == 0 {
		start = defaultStartPort
	}
	if end == 0 {
		end = defaultEndPort
	}
	if end < start {
		end = start
	}
	return start, end
}

// listenURL renders the startup URL for a bound listener.
func listenURL(ln net.Listener) string {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return "http://" + ln.Addr().String() + "/"
	}
	host := addr.IP.String()
	if addr.IP == nil || addr.IP.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(addr.Port)) + "/"
}

func isNonLoopback(ln net.Listener) bool {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return false
	}
	return !addr.IP.IsLoopback()
}

// serveServer loads optional campaign state, binds, and serves until ctx ends.
func serveServer(ctx context.Context, cfg serverConfig) error {
	s := newServer(cfg.Dev)

	if cfg.CampaignFile != "" {
		campaign, err := loadCampaign(cfg.CampaignFile)
		if err != nil {
			return err
		}
		s.SetCampaign(campaign)
		slog.Info("Campaign loaded",
			"path", campaign.Path,
			"characters", len(campaign.Characters))
	} else {
		slog.Info("No campaign loaded; start with a db.xml path or load one in the UI")
	}

	ln, err := cfg.listen()
	if err != nil {
		return err
	}
	defer ln.Close()

	if isNonLoopback(ln) {
		slog.Warn("Binding a non-loopback address; token auth arrives in Phase 5",
			"addr", ln.Addr().String())
	}
	slog.Info("Server listening", "url", listenURL(ln))

	if err := serveHTTP(ctx, newHTTPServer(s), ln); err != nil {
		return err
	}
	slog.Info("Server stopped")
	return nil
}

func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// serveHTTP serves until ctx is cancelled, then shuts down within 5 seconds.
func serveHTTP(ctx context.Context, srv *http.Server, ln net.Listener) error {
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutting down: %w", err)
		}
		return nil
	}
}
