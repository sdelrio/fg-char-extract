package server

import (
	"bytes"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/extract"
	"github.com/sdelrio/fg-char-extract/internal/views"
)

// extractFormState is the submitted extraction form, kept so no-JavaScript
// full-page responses can re-render the same selection and values.
type extractFormState struct {
	IDs     []string
	All     bool
	Only    string
	Out     string
	Files   map[string]string
	Dirs    map[string]string
	Pattern string
	Preview string
}

// handleExtract writes the selected characters using validated destinations.
func (s *Server) handleExtract(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before extracting characters.")
		return
	}

	if err := r.ParseForm(); err != nil {
		s.renderExtractError(w, r, campaign, extractFormState{}, http.StatusBadRequest,
			"Could not read the form. Try again.")
		return
	}

	state := readExtractForm(r, campaign.Characters)
	characters, err := extract.Select(campaign, state.IDs, state.All, state.Only)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	targets, err := extract.BuildTargets(characters,
		character.CampaignStem(campaign.Path), state.Out, state.Files, state.Dirs)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	if err := extract.Write(targets); err != nil {
		s.log.Error().Err(err).Msg("Extracting characters")
		s.renderExtractError(w, r, campaign, state, http.StatusInternalServerError,
			"Could not write the character files. Check the server log for details.")
		return
	}

	result := extractResult(targets)
	s.log.Info().
		Int("count", len(targets)).
		Strs("files", extract.Paths(targets)).
		Msg("Characters extracted")

	if isHTMXRequest(r) {
		s.renderHTML(w, r, http.StatusOK, views.ExtractResult(result))
		return
	}

	data := newLibraryData(campaign, "", views.CharacterDetailData{})
	applyExtractForm(&data, state)
	data.HasResult = true
	data.Result = result
	s.renderLibrary(w, r, http.StatusOK, data)
}

// campaignZipFilename names the selection archive after the loaded campaign
// file: /campaigns/db.xml -> db-characters.zip. A path without a usable stem
// falls back to characters.zip.
func campaignZipFilename(path string) string {
	stem := character.CampaignStem(path)
	if stem == "" {
		return "characters.zip"
	}
	return stem + "-characters.zip"
}

// attachmentDisposition builds an RFC 2231-safe Content-Disposition value.
// FormatMediaType quotes and escapes the name, and percent-encodes non-ASCII
// ones, so a campaign file name cannot inject header lines.
func attachmentDisposition(filename string) string {
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	if disposition == "" {
		return `attachment; filename="characters.zip"`
	}
	return disposition
}

// handleDownload sends the selected characters as an in-memory ZIP.
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before downloading characters.")
		return
	}

	if err := r.ParseForm(); err != nil {
		s.renderExtractError(w, r, campaign, extractFormState{}, http.StatusBadRequest,
			"Could not read the form. Try again.")
		return
	}

	state := readExtractForm(r, campaign.Characters)
	characters, err := extract.Select(campaign, state.IDs, state.All, state.Only)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	targets, err := extract.BuildDownloadTargets(characters,
		character.CampaignStem(campaign.Path), state.Files)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	archive, err := extract.Zip(targets)
	if err != nil {
		s.log.Error().Err(err).Msg("Building character ZIP")
		s.renderExtractError(w, r, campaign, state, http.StatusInternalServerError,
			"Could not build the ZIP. Check the server log for details.")
		return
	}

	s.log.Info().Int("count", len(targets)).Msg("Characters downloaded")

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", attachmentDisposition(campaignZipFilename(campaign.Path)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(archive); err != nil {
		s.log.Error().Err(err).Msg("Writing character ZIP")
	}
}

// handleCharacterDownload sends one character's filtered XML as an attachment.
// It is a GET, so it never writes to the output directory.
func (s *Server) handleCharacterDownload(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before downloading a character.")
		return
	}

	c := campaign.ByID(r.PathValue("id"))
	if c == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Character not found",
			"That character is not in the loaded campaign.")
		return
	}

	name, err := character.NormalizeFilename(r.URL.Query().Get("name"),
		character.CampaignStem(campaign.Path), c)
	if err != nil {
		s.renderErrorPage(w, r, http.StatusBadRequest,
			"Could not download character",
			"Choose a plain .xml file name without folders, reserved names, or a trailing dot.")
		return
	}

	var buf bytes.Buffer
	if err := character.Encode(&buf, c); err != nil {
		s.log.Error().Str("id", c.ID).Err(err).Msg("Encoding character download")
		s.renderErrorPage(w, r, http.StatusInternalServerError,
			"Could not download character",
			"The character could not be rendered. Check the server log for details.")
		return
	}

	disposition := attachmentDisposition(name)
	s.log.Info().Str("id", c.ID).Str("filename", name).Msg("Character downloaded")

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(buf.Bytes()); err != nil {
		s.log.Error().Err(err).Msg("Writing character download")
	}
}

// handleSaveDialog renders the directory/filename picker; it never writes.
func (s *Server) handleSaveDialog(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before choosing an output directory.")
		return
	}

	query := r.URL.Query()
	id := strings.TrimSpace(query.Get("id"))
	c := campaign.ByID(id)
	if c == nil {
		s.renderHTML(w, r, http.StatusNotFound, views.SaveDialog(views.SaveDialogData{
			ID:            id,
			CharacterName: "character",
			Error:         "Character not found.",
		}))
		return
	}

	name := strings.TrimSpace(query.Get("name"))
	if name == "" {
		name = character.Filename(character.CampaignStem(campaign.Path), c)
	}

	workDir, err := os.Getwd()
	if err != nil {
		s.renderSaveDialogError(w, r, http.StatusInternalServerError, c, name,
			"Could not determine the working directory.")
		return
	}
	dir, err := extract.ResolveDir(query.Get("dir"), workDir)
	if err != nil {
		s.renderSaveDialogError(w, r, http.StatusBadRequest, c, name,
			"Could not open that directory. Choose an existing folder.")
		return
	}

	parentHref, dirs, err := listDirectories(dir, func(entry string) string {
		return saveDialogHref(entry, name, c.ID)
	})
	if err != nil {
		s.renderSaveDialogError(w, r, http.StatusBadRequest, c, name,
			"Could not open that directory. Choose an existing folder.")
		return
	}

	s.renderHTML(w, r, http.StatusOK, views.SaveDialog(views.SaveDialogData{
		ID:            c.ID,
		CharacterName: characterDisplayName(c),
		Filename:      name,
		Dir:           dir,
		ParentHref:    parentHref,
		Dirs:          dirs,
	}))
}

// handleOutputDialog renders the global output-directory picker. It lists
// directories only, never chooses a filename, and never submits or writes.
func (s *Server) handleOutputDialog(w http.ResponseWriter, r *http.Request) {
	workDir, err := os.Getwd()
	if err != nil {
		s.renderOutputDialogError(w, r, http.StatusInternalServerError,
			"Could not determine the working directory.")
		return
	}

	dir, err := extract.ResolveDir(r.URL.Query().Get("dir"), workDir)
	if err != nil {
		// Keep the picker usable by listing the working directory it fell back
		// to, so the parent row can still navigate somewhere real.
		s.renderOutputDialog(w, r, http.StatusBadRequest, workDir,
			"Could not open that directory. Choose an existing folder.")
		return
	}

	s.renderOutputDialog(w, r, http.StatusOK, dir, "")
}

// renderOutputDialog writes the directory picker; a read failure hides the
// path and returns a generic 500.
func (s *Server) renderOutputDialog(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	dir, message string,
) {
	parentHref, dirs, err := listDirectories(dir, outputDialogHref)
	if err != nil {
		s.log.Error().Str("dir", dir).Err(err).Msg("Reading output directory")
		s.renderOutputDialogError(w, r, http.StatusInternalServerError,
			"Could not read that directory. Check the server log for details.")
		return
	}

	data := views.OutputDialogData{
		Dir:        dir,
		ParentHref: parentHref,
		Dirs:       dirs,
		Error:      message,
	}
	if parentHref != "" {
		data.AutofocusHref = parentHref
	}
	s.renderHTML(w, r, status, views.OutputDialog(data))
}

func (s *Server) renderOutputDialogError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	message string,
) {
	s.renderHTML(w, r, status, views.OutputDialog(views.OutputDialogData{
		Error: message,
	}))
}

// listDirectories reads dir and projects its immediate subdirectories into the
// dialog view model, linking each through href. It never lists files.
func listDirectories(dir string, href func(string) string) (string, []views.BrowseEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil, err
	}

	parentHref := ""
	if parent := filepath.Dir(dir); parent != dir {
		parentHref = href(parent)
	}

	dirs := make([]views.BrowseEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		entryPath := filepath.Join(dir, entry.Name())
		dirs = append(dirs, views.BrowseEntry{
			Name: entry.Name(),
			Path: entryPath,
			Href: href(entryPath),
		})
	}
	return parentHref, dirs, nil
}

func readExtractForm(r *http.Request, characters []character.Character) extractFormState {
	state := extractFormState{
		IDs:   r.Form["id"],
		All:   r.FormValue("all") == "1",
		Only:  r.FormValue("only"),
		Out:   r.FormValue("out"),
		Files: make(map[string]string, len(characters)),
		Dirs:  make(map[string]string, len(characters)),
	}
	for i := range characters {
		state.Files[characters[i].ID] = r.FormValue("file_" + characters[i].ID)
		state.Dirs[characters[i].ID] = r.FormValue("dir_" + characters[i].ID)
	}
	return state
}

func applyExtractForm(data *views.LibraryData, state extractFormState) {
	if strings.TrimSpace(state.Out) != "" {
		data.OutputDir = state.Out
	}

	selected := make(map[string]struct{}, len(state.IDs))
	for _, id := range state.IDs {
		selected[id] = struct{}{}
	}

	for i := range data.Characters {
		item := &data.Characters[i]
		switch {
		case strings.TrimSpace(state.Only) != "":
			item.Selected = item.ID == strings.TrimSpace(state.Only)
		case state.All:
			item.Selected = true
		default:
			_, item.Selected = selected[item.ID]
		}

		if raw, ok := state.Files[item.ID]; ok && strings.TrimSpace(raw) != "" {
			item.Filename = raw
		}
		if raw := strings.TrimSpace(state.Dirs[item.ID]); raw != "" {
			item.Dir = raw
		}
		dialogDir := item.Dir
		if dialogDir == "" {
			dialogDir = data.OutputDir
		}
		item.SaveDialogHref = saveDialogHref(dialogDir, item.Filename, item.ID)
	}
}

func extractResult(targets []extract.Target) views.ExtractResultData {
	files := make([]views.ExtractFile, len(targets))
	for i := range targets {
		files[i] = views.ExtractFile{Dir: targets[i].Dir, Name: targets[i].Name}
	}
	return views.ExtractResultData{Count: len(targets), Files: files}
}

func (s *Server) renderExtractError(
	w http.ResponseWriter,
	r *http.Request,
	campaign *character.Campaign,
	state extractFormState,
	status int,
	message string,
) {
	result := views.ExtractResultData{Error: message}
	if isHTMXRequest(r) {
		s.renderHTML(w, r, status, views.ExtractResult(result))
		return
	}

	data := newLibraryData(campaign, "", views.CharacterDetailData{})
	applyExtractForm(&data, state)
	data.HasResult = true
	data.Result = result
	s.renderLibrary(w, r, status, data)
}

func (s *Server) renderSaveDialogError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	character *character.Character,
	filename, message string,
) {
	s.renderHTML(w, r, status, views.SaveDialog(views.SaveDialogData{
		ID:            character.ID,
		CharacterName: characterDisplayName(character),
		Filename:      filename,
		Error:         message,
	}))
}

func characterDisplayName(c *character.Character) string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	return c.ID
}

func saveDialogHref(dir, name, id string) string {
	return "/save-dialog?" + url.Values{
		"dir":  {dir},
		"name": {name},
		"id":   {id},
	}.Encode()
}

func outputDialogHref(dir string) string {
	return "/output-dialog?" + url.Values{"dir": {dir}}.Encode()
}
