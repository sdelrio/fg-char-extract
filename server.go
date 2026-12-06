package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
// populated before listening when a CLI filename is supplied, or by
// POST /campaign from the loader.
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

// server is the HTTP handler: campaign state, optional auth token, build
// version, and the static tree.
type server struct {
	mu        sync.RWMutex
	campaign  *Campaign
	authToken string
	version   string
	static    http.Handler
	mux       *http.ServeMux
}

func newServer(dev bool) *server {
	s := &server{version: version, static: staticHandler(staticFS, dev)}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", s.static)
	mux.Handle("POST /campaign", http.HandlerFunc(s.handleCampaign))
	mux.Handle("GET /browse", http.HandlerFunc(s.handleBrowse))
	mux.Handle("GET /save-dialog", http.HandlerFunc(s.handleSaveDialog))
	mux.Handle("GET /characters/{id}", http.HandlerFunc(s.handleCharacter))
	mux.Handle("GET /characters/{id}/download", http.HandlerFunc(s.handleCharacterDownload))
	mux.Handle("POST /extract", http.HandlerFunc(s.handleExtract))
	mux.Handle("POST /download", http.HandlerFunc(s.handleDownload))
	mux.Handle("GET /", http.HandlerFunc(s.handleIndex))
	s.mux = mux
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)

	if !s.authorize(w, r) {
		return
	}
	if !sameOriginRequest(r) {
		s.renderErrorPage(w, r, http.StatusForbidden,
			"Cross-origin request blocked",
			"This form can only be submitted from the server's own origin.")
		return
	}

	s.mux.ServeHTTP(w, r)
}

// SetCampaign replaces the campaign state. The server never reloads after a
// successful load; the hook exists for startup and for the loader.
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

// SetToken enables token auth for non-loopback binds. It is set once before
// serving; an empty token disables auth.
func (s *server) SetToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authToken = token
}

// Token returns the configured auth token, or "" when auth is disabled.
func (s *server) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.authToken
}

// SetVersion overrides the build version rendered in the UI.
func (s *server) SetVersion(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.version = v
}

// Version returns the build version rendered in the UI.
func (s *server) Version() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.version
}

// pageData builds the full-page shell data for this server.
func (s *server) pageData(
	title, eyebrow, activeNav string,
	content templ.Component,
) views.PageData {
	return views.PageData{
		Title:     title,
		Eyebrow:   eyebrow,
		ActiveNav: activeNav,
		Version:   s.Version(),
		Content:   content,
	}
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Page not found", "The requested page does not exist.")
		return
	}

	campaign := s.Campaign()
	if campaign == nil {
		renderHTML(w, r, http.StatusOK, views.Layout(s.pageData(
			"Load a Campaign", "Library", "library",
			views.Loader(views.LoaderData{}))))
		return
	}

	s.renderLibrary(w, r, http.StatusOK, newLibraryData(campaign, "", views.CharacterDetailData{}))
}

// handleCampaign loads one campaign from a server-side path. Loading succeeds
// at most once per process; later requests keep the existing campaign.
func (s *server) handleCampaign(w http.ResponseWriter, r *http.Request) {
	if s.Campaign() != nil {
		s.renderErrorPage(w, r, http.StatusConflict,
			"Campaign already loaded",
			"A campaign is already loaded. Restart the server to switch campaigns.")
		return
	}

	if err := r.ParseForm(); err != nil {
		s.renderLoaderError(w, r, http.StatusBadRequest, "",
			"Could not read the form. Try again.")
		return
	}

	raw := strings.TrimSpace(r.FormValue("path"))
	if raw == "" {
		s.renderLoaderError(w, r, http.StatusBadRequest, "",
			"Enter a campaign path or browse for a db.xml file.")
		return
	}

	campaign, err := loadCampaign(raw)
	if err != nil {
		slog.Warn("Campaign load failed", "path", raw, "error", err)
		s.renderLoaderError(w, r, http.StatusBadRequest, raw,
			"Could not load that campaign. Check that the path points to a readable db.xml file.")
		return
	}

	if !s.setCampaignIfEmpty(campaign) {
		s.renderErrorPage(w, r, http.StatusConflict,
			"Campaign already loaded",
			"A campaign is already loaded. Restart the server to switch campaigns.")
		return
	}

	slog.Info("Campaign loaded",
		"path", campaign.Path,
		"characters", len(campaign.Characters))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleBrowse lists the parent, directories, and XML files under a
// server-side path. Once a campaign is loaded the browser is no longer useful.
func (s *server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	if s.Campaign() != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	raw := strings.TrimSpace(r.URL.Query().Get("path"))
	if raw == "" {
		cwd, err := os.Getwd()
		if err != nil {
			s.renderBrowseError(w, r, http.StatusBadRequest, "",
				"Could not determine the working directory.")
			return
		}
		raw = cwd
	}

	if strings.ContainsRune(raw, '\x00') {
		s.renderBrowseError(w, r, http.StatusBadRequest, "",
			"Could not open that directory. Check that it exists and is readable.")
		return
	}

	abs, err := filepath.Abs(raw)
	if err != nil {
		s.renderBrowseError(w, r, http.StatusBadRequest, raw,
			"Could not open that directory. Check that it exists and is readable.")
		return
	}
	clean := filepath.Clean(abs)

	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		s.renderBrowseError(w, r, http.StatusBadRequest, clean,
			"Could not open that directory. Check that it exists and is readable.")
		return
	}

	entries, err := os.ReadDir(clean)
	if err != nil {
		s.renderBrowseError(w, r, http.StatusBadRequest, clean,
			"Could not open that directory. Check that it exists and is readable.")
		return
	}

	data := views.BrowseData{Path: clean}
	if parent := filepath.Dir(clean); parent != clean {
		data.ParentHref = browseHref(parent)
	}
	for _, entry := range entries {
		entryPath := filepath.Join(clean, entry.Name())
		if entry.IsDir() {
			data.Dirs = append(data.Dirs, views.BrowseEntry{
				Name: entry.Name(),
				Path: entryPath,
				Href: browseHref(entryPath),
			})
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".xml") {
			data.Files = append(data.Files, views.BrowseEntry{
				Name: entry.Name(),
				Path: entryPath,
				Href: browseHref(entryPath),
			})
		}
	}

	renderHTML(w, r, http.StatusOK, views.Layout(s.pageData(
		"Browse", "Library", "library", views.Browse(data))))
}

// handleCharacter renders a character preview, either as an htmx fragment or
// as the full library shell with that character selected.
func (s *server) handleCharacter(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Character not found",
			"Load a campaign before previewing a character.")
		return
	}

	character := campaign.characterByID(id)
	if character == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Character not found",
			"That character is not in the loaded campaign.")
		return
	}

	detail, err := characterDetail(character, r.URL.Query().Get("name"))
	if err != nil {
		slog.Error("Encoding character preview", "id", character.ID, "error", err)
		s.renderErrorPage(w, r, http.StatusInternalServerError,
			"Could not render character",
			"The character could not be rendered. Check the server log for details.")
		return
	}

	if isHTMXRequest(r) {
		renderHTML(w, r, http.StatusOK, views.CharacterDetail(detail))
		return
	}

	s.renderLibrary(w, r, http.StatusOK, newLibraryData(campaign, id, detail))
}

// setCampaignIfEmpty installs a campaign only when none is loaded.
func (s *server) setCampaignIfEmpty(c *Campaign) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.campaign != nil {
		return false
	}
	s.campaign = c
	return true
}

// newLibraryData builds the default loaded-campaign view model.
func newLibraryData(campaign *Campaign, selectedID string, detail views.CharacterDetailData) views.LibraryData {
	outputDir := "."
	if cwd, err := os.Getwd(); err == nil {
		outputDir = cwd
	}

	return views.LibraryData{
		CampaignPath: campaign.Path,
		Characters:   characterItems(campaign.Characters, outputDir),
		SelectedID:   selectedID,
		Detail:       detail,
		OutputDir:    outputDir,
	}
}

// renderLibrary writes the loaded-campaign page.
func (s *server) renderLibrary(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	data views.LibraryData,
) {
	renderHTML(w, r, status, views.Layout(s.pageData(
		"Character Sheets", "Extract", "library", views.Library(data))))
}

func characterItems(characters []Character, outputDir string) []views.CharacterItem {
	items := make([]views.CharacterItem, len(characters))
	for i := range characters {
		filename := characterFilename(&characters[i])
		items[i] = views.CharacterItem{
			ID:             characters[i].ID,
			Name:           characters[i].Name,
			Level:          characters[i].Level,
			Filename:       filename,
			SaveDialogHref: saveDialogHref(outputDir, filename, characters[i].ID),
		}
	}
	return items
}

func characterDetail(c *Character, requestedName string) (views.CharacterDetailData, error) {
	var buf bytes.Buffer
	if err := encodeCharacter(&buf, c); err != nil {
		return views.CharacterDetailData{}, fmt.Errorf("encoding %s: %w", c.ID, err)
	}
	filename, err := normalizeFilename(requestedName, c)
	if err != nil {
		// The preview must still render; an invalid suggestion falls back.
		filename = characterFilename(c)
	}
	return views.CharacterDetailData{
		Character: views.CharacterItem{
			ID:       c.ID,
			Name:     c.Name,
			Level:    c.Level,
			Filename: filename,
		},
		ProfBonus:    c.ProfBonus,
		XML:          buf.String(),
		DownloadHref: characterDownloadHref(c.ID, filename),
	}, nil
}

// characterDownloadHref links the preview to the single-character download.
func characterDownloadHref(id, name string) string {
	return "/characters/" + id + "/download?" + url.Values{"name": {name}}.Encode()
}

func isHTMXRequest(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("HX-Request")), "true")
}

func browseHref(dir string) string {
	return "/browse?" + url.Values{"path": {dir}}.Encode()
}

func (s *server) renderLoaderError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	path, message string,
) {
	renderHTML(w, r, status, views.Layout(s.pageData(
		"Load a Campaign", "Library", "library",
		views.Loader(views.LoaderData{Path: path, Error: message}))))
}

func (s *server) renderBrowseError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	path, message string,
) {
	renderHTML(w, r, status, views.Layout(s.pageData(
		"Browse", "Library", "library",
		views.Browse(views.BrowseData{Path: path, Error: message}))))
}

func (s *server) renderErrorPage(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	title, message string,
) {
	renderHTML(w, r, status, views.Layout(s.pageData(
		title, "Extract", "", views.ErrorPanel(message))))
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

// configureAuth enables token auth for a non-loopback listener and returns the
// startup URL to log. Loopback listeners stay token-free.
func configureAuth(s *server, ln net.Listener) (string, error) {
	base := listenURL(ln)
	if !isNonLoopback(ln) {
		return base, nil
	}
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	s.SetToken(token)
	return authenticatedURL(base, token), nil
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

	startupURL, err := configureAuth(s, ln)
	if err != nil {
		return err
	}
	slog.Info("Server listening", "url", startupURL)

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
