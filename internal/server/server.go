// Package server serves the local web UI. It holds the one-time campaign
// state, routes requests to the handlers, selects the listener, and shuts
// down gracefully.
package server

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/a-h/templ"
	"github.com/sdelrio/fg-char-extract/internal/auth"
	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/logging"
	"github.com/sdelrio/fg-char-extract/internal/views"
	"github.com/sdelrio/fg-char-extract/web"
)

// Config configures Serve: listener selection, the optional startup campaign,
// build metadata, and diagnostics. New reads every field except Addr,
// StartPort, EndPort, and CampaignFile.
type Config struct {
	Addr         string
	StartPort    int
	EndPort      int
	CampaignFile string
	Dev          bool
	Version      string
	Logger       logging.Logger
}

// Server is the HTTP handler: campaign state, optional auth token, build
// version, diagnostics, and the static tree.
type Server struct {
	mu        sync.RWMutex
	campaign  *character.Campaign
	authToken string
	version   string
	static    http.Handler
	log       logging.Logger
	mux       *http.ServeMux
}

// New returns a server with no campaign. cfg.Dev selects the development
// cache policy for static assets, cfg.Version is rendered in the footer, and
// cfg.Logger receives diagnostics. A zero logger stays silent.
func New(cfg Config) *Server {
	s := &Server{
		version: cfg.Version,
		static:  staticHandler(web.Static(), cfg.Dev),
		log:     cfg.Logger,
	}
	mux := http.NewServeMux()
	mux.Handle("GET /static/", s.static)
	mux.Handle("POST /campaign", http.HandlerFunc(s.handleCampaign))
	mux.Handle("GET /campaign", http.HandlerFunc(s.handleCampaignPage))
	mux.Handle("GET /load", http.HandlerFunc(s.handleLoad))
	mux.Handle("GET /browse", http.HandlerFunc(s.handleBrowse))
	mux.Handle("GET /save-dialog", http.HandlerFunc(s.handleSaveDialog))
	mux.Handle("GET /output-dialog", http.HandlerFunc(s.handleOutputDialog))
	mux.Handle("GET /characters/{id}", http.HandlerFunc(s.handleCharacter))
	mux.Handle("GET /characters/{id}/download", http.HandlerFunc(s.handleCharacterDownload))
	mux.Handle("POST /extract", http.HandlerFunc(s.handleExtract))
	mux.Handle("POST /filenames", http.HandlerFunc(s.handleBulkRename))
	mux.Handle("POST /download", http.HandlerFunc(s.handleDownload))
	mux.Handle("GET /", http.HandlerFunc(s.handleIndex))
	s.mux = mux
	return s
}

// ServeHTTP applies the security headers, token auth, and same-origin check
// to every request before routing it.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth.SetSecurityHeaders(w)

	if !auth.Authorize(w, r, s.Token()) {
		return
	}
	if !auth.SameOriginRequest(r) {
		s.renderErrorPage(w, r, http.StatusForbidden,
			"Cross-origin request blocked",
			"This form can only be submitted from the server's own origin.")
		return
	}

	s.mux.ServeHTTP(w, r)
}

// SetCampaign replaces the campaign state. The server never reloads after a
// successful load; the hook exists for startup and for the loader.
func (s *Server) SetCampaign(c *character.Campaign) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.campaign = c
}

// Campaign returns the current campaign, or nil when none is loaded.
func (s *Server) Campaign() *character.Campaign {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.campaign
}

// SetToken enables token auth for non-loopback binds. It is set once before
// serving; an empty token disables auth.
func (s *Server) SetToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authToken = token
}

// Token returns the configured auth token, or "" when auth is disabled.
func (s *Server) Token() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.authToken
}

// setCampaignIfEmpty installs a campaign only when none is loaded.
func (s *Server) setCampaignIfEmpty(c *character.Campaign) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.campaign != nil {
		return false
	}
	s.campaign = c
	return true
}

// pageData builds the full-page shell data for this server.
func (s *Server) pageData(
	title, eyebrow, activeNav string,
	content templ.Component,
) views.PageData {
	return views.PageData{
		Title:     title,
		Eyebrow:   eyebrow,
		ActiveNav: activeNav,
		Version:   s.version,
		Content:   content,
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Page not found", "The requested page does not exist.")
		return
	}

	campaign := s.Campaign()
	if campaign == nil {
		http.Redirect(w, r, "/campaign", http.StatusSeeOther)
		return
	}

	s.renderLibrary(w, r, http.StatusOK, newLibraryData(campaign, "", views.CharacterDetailData{}))
}

// handleCampaignPage renders the campaign page: the loader when nothing is
// loaded, or the campaign summary with the switch action.
func (s *Server) handleCampaignPage(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderHTML(w, r, http.StatusOK, views.Layout(s.pageData(
			"Load a Campaign", "Campaign", "campaign",
			views.Loader(loaderData("", false, "")))))
		return
	}

	s.renderHTML(w, r, http.StatusOK, views.Layout(s.pageData(
		"Campaign", "Campaign", "campaign",
		views.Campaign(views.CampaignData{
			Path:  campaign.Path,
			Count: len(campaign.Characters),
		}))))
}

// handleCampaign loads one campaign from a server-side path. A loaded campaign
// is replaced only when the form carries replace=1, so a stale tab cannot
// clobber the current campaign by accident.
func (s *Server) handleCampaign(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderLoaderError(w, r, http.StatusBadRequest,
			views.LoaderData{Error: "Could not read the form. Try again."})
		return
	}

	replacing := r.FormValue("replace") == "1"
	if s.Campaign() != nil && !replacing {
		s.renderErrorPage(w, r, http.StatusConflict,
			"Campaign already loaded",
			"A campaign is already loaded. Use Load another… to replace it.")
		return
	}

	raw := strings.TrimSpace(r.FormValue("path"))
	if raw == "" {
		s.renderLoaderError(w, r, http.StatusBadRequest,
			loaderData("", replacing, "Enter a campaign path or browse for a db.xml file."))
		return
	}

	campaign, err := character.LoadCampaign(raw)
	if err != nil {
		s.log.Warn().Str("path", raw).Err(err).Msg("Campaign load failed")
		s.renderLoaderError(w, r, http.StatusBadRequest,
			loaderData(raw, replacing, loadFailureMessage(err)))
		return
	}

	if replacing {
		s.SetCampaign(campaign)
	} else if !s.setCampaignIfEmpty(campaign) {
		s.renderErrorPage(w, r, http.StatusConflict,
			"Campaign already loaded",
			"A campaign is already loaded. Use Load another… to replace it.")
		return
	}

	s.log.Info().
		Str("path", campaign.Path).
		Int("characters", len(campaign.Characters)).
		Msg("Campaign loaded")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// handleLoad renders the loader. With a campaign loaded it becomes the switch
// form, prefilled with the current path and an explicit replace flag.
func (s *Server) handleLoad(w http.ResponseWriter, r *http.Request) {
	data := loaderData("", false, "")
	if campaign := s.Campaign(); campaign != nil {
		data = loaderData(campaign.Path, true, "")
	}
	s.renderHTML(w, r, http.StatusOK, views.Layout(s.pageData(
		"Load a Campaign", "Campaign", "campaign", views.Loader(data))))
}

// Loader error copy. Campaign identity failures get their own guidance;
// everything else keeps the generic readable-file message.
const (
	loadNotCampaignMessage = "That file is not a Fantasy Grounds campaign database. " +
		"Choose the campaign's db.xml, not an exported character or another XML file."
	loadEmptyCampaignMessage = "That campaign database has no characters to extract. " +
		"Create a character in Fantasy Grounds and load the file again."
	loadGenericMessage = "Could not load that campaign. " +
		"Check that the path points to a readable db.xml file."
)

// loadFailureMessage maps a campaign load failure to the loader copy, so a
// wrong file, an empty campaign, and a corrupt file stay distinguishable.
func loadFailureMessage(err error) string {
	switch {
	case errors.Is(err, character.ErrNotCampaign):
		return loadNotCampaignMessage
	case errors.Is(err, character.ErrEmptyCampaign):
		return loadEmptyCampaignMessage
	default:
		return loadGenericMessage
	}
}

// loaderWarning explains what replacing discards.
const loaderWarning = "Loading another campaign replaces the current campaign. " +
	"Your selection and filename edits will be discarded."

// loaderData builds loader view data, including the warning for the switch flow.
func loaderData(path string, replacing bool, message string) views.LoaderData {
	data := views.LoaderData{Path: path, Error: message, Replacing: replacing}
	if replacing {
		data.Warning = loaderWarning
	}
	return data
}

// handleBrowse lists the parent, directories, and XML files under a
// server-side path. It stays available while a campaign is loaded so the
// switch loader can browse for a replacement.
func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	replacing := s.Campaign() != nil

	raw := strings.TrimSpace(r.URL.Query().Get("path"))
	if raw == "" {
		cwd, err := os.Getwd()
		if err != nil {
			s.renderBrowseError(w, r, http.StatusBadRequest, "",
				replacing, "Could not determine the working directory.")
			return
		}
		raw = cwd
	}

	if strings.ContainsRune(raw, '\x00') {
		s.renderBrowseError(w, r, http.StatusBadRequest, "",
			replacing, "Could not open that directory. Check that it exists and is readable.")
		return
	}

	abs, err := filepath.Abs(raw)
	if err != nil {
		s.renderBrowseError(w, r, http.StatusBadRequest, raw,
			replacing, "Could not open that directory. Check that it exists and is readable.")
		return
	}
	clean := filepath.Clean(abs)

	// The browse endpoint intentionally inspects a user-supplied absolute path;
	// it only checks that the path is a readable directory and never writes.
	info, err := os.Stat(clean) // #nosec G703 -- server-side file browser
	if err != nil || !info.IsDir() {
		s.renderBrowseError(w, r, http.StatusBadRequest, clean,
			replacing, "Could not open that directory. Check that it exists and is readable.")
		return
	}

	entries, err := os.ReadDir(clean)
	if err != nil {
		s.renderBrowseError(w, r, http.StatusBadRequest, clean,
			replacing, "Could not open that directory. Check that it exists and is readable.")
		return
	}

	data := views.BrowseData{Path: clean, Replacing: replacing}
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

	s.renderHTML(w, r, http.StatusOK, views.Layout(s.pageData(
		"Browse", "Campaign", "campaign", views.Browse(data))))
}

// handleCharacter renders a character preview, either as an htmx fragment or
// as the full library shell with that character selected.
func (s *Server) handleCharacter(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Character not found",
			"Load a campaign before previewing a character.")
		return
	}

	c := campaign.ByID(id)
	if c == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Character not found",
			"That character is not in the loaded campaign.")
		return
	}

	detail, err := characterDetail(c,
		character.CampaignStem(campaign.Path), r.URL.Query().Get("name"))
	if err != nil {
		s.log.Error().Str("id", c.ID).Err(err).Msg("Encoding character preview")
		s.renderErrorPage(w, r, http.StatusInternalServerError,
			"Could not render character",
			"The character could not be rendered. Check the server log for details.")
		return
	}

	if isHTMXRequest(r) {
		s.renderHTML(w, r, http.StatusOK, views.CharacterDetail(detail))
		return
	}

	s.renderLibrary(w, r, http.StatusOK, newLibraryData(campaign, id, detail))
}

// newLibraryData builds the default loaded-campaign view model.
func newLibraryData(campaign *character.Campaign, selectedID string, detail views.CharacterDetailData) views.LibraryData {
	outputDir := "."
	if cwd, err := os.Getwd(); err == nil {
		outputDir = cwd
	}

	campaignBase := character.CampaignStem(campaign.Path)
	return views.LibraryData{
		CampaignPath: campaign.Path,
		CampaignStem: campaignBase,
		Characters:   characterItems(campaign.Characters, campaignBase, outputDir),
		SelectedID:   selectedID,
		Detail:       detail,
		OutputDir:    outputDir,
		ZipFilename:  campaignZipFilename(campaign.Path),
	}
}

// renderLibrary writes the loaded-campaign page.
func (s *Server) renderLibrary(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	data views.LibraryData,
) {
	s.renderHTML(w, r, status, views.Layout(s.pageData(
		"Character Sheets", "Characters", "characters", views.Library(data))))
}

func characterItems(
	characters []character.Character, campaignBase, outputDir string,
) []views.CharacterItem {
	items := make([]views.CharacterItem, len(characters))
	for i := range characters {
		filename := character.Filename(campaignBase, &characters[i])
		items[i] = views.CharacterItem{
			ID:             characters[i].ID,
			Name:           characters[i].Name,
			Level:          characters[i].Level,
			Classes:        characterClasses(characters[i].Classes),
			Filename:       filename,
			SaveDialogHref: saveDialogHref(outputDir, filename, characters[i].ID),
		}
	}
	return items
}

// characterClasses maps parsed classes into the presentation model.
func characterClasses(classes []character.CharacterClass) []views.CharacterClass {
	if len(classes) == 0 {
		return nil
	}
	out := make([]views.CharacterClass, len(classes))
	for i, class := range classes {
		out[i] = views.CharacterClass{Name: class.Name, Level: class.Level}
	}
	return out
}

// characterSkills maps parsed skill totals into the presentation model.
func characterSkills(skills []character.CharacterSkill) []views.CharacterSkill {
	if len(skills) == 0 {
		return nil
	}
	out := make([]views.CharacterSkill, len(skills))
	for i, skill := range skills {
		out[i] = views.CharacterSkill{
			Name:  skill.Name,
			Total: skill.Total,
			Prof:  skill.Prof,
		}
	}
	return out
}

func characterDetail(
	c *character.Character, campaignBase, requestedName string,
) (views.CharacterDetailData, error) {
	var buf bytes.Buffer
	if err := character.Encode(&buf, c); err != nil {
		return views.CharacterDetailData{}, fmt.Errorf("encoding %s: %w", c.ID, err)
	}
	filename, err := character.NormalizeFilename(requestedName, campaignBase, c)
	if err != nil {
		// The preview must still render; an invalid suggestion falls back.
		filename = character.Filename(campaignBase, c)
	}
	return views.CharacterDetailData{
		Character: views.CharacterItem{
			ID:       c.ID,
			Name:     c.Name,
			Level:    c.Level,
			Classes:  characterClasses(c.Classes),
			Filename: filename,
		},
		ProfBonus:         c.ProfBonus,
		Abilities:         views.CharacterAbilities(c.AbilityBonuses),
		Skills:            characterSkills(c.Skills),
		ExperienceCurrent: c.Experience.Current,
		ExperienceNeeded:  c.Experience.Needed,
		XML:               buf.String(),
		DownloadHref:      characterDownloadHref(c.ID, filename),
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

func (s *Server) renderLoaderError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	data views.LoaderData,
) {
	s.renderHTML(w, r, status, views.Layout(s.pageData(
		"Load a Campaign", "Campaign", "campaign",
		views.Loader(data))))
}

func (s *Server) renderBrowseError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	path string,
	replacing bool,
	message string,
) {
	s.renderHTML(w, r, status, views.Layout(s.pageData(
		"Browse", "Campaign", "campaign",
		views.Browse(views.BrowseData{
			Path:      path,
			Error:     message,
			Replacing: replacing,
		}))))
}

func (s *Server) renderErrorPage(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	title, message string,
) {
	s.renderHTML(w, r, status, views.Layout(s.pageData(
		title, "Extract", "", views.ErrorPanel(message))))
}

// renderHTML writes an HTML response with the dynamic cache policy.
func (s *Server) renderHTML(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "HX-Request")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error().Err(err).Msg("Rendering view")
	}
}
