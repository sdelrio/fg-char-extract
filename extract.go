package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sdelrio/fg-char-extract/web/views"
)

var errNoSelection = errors.New("Select at least one character.")

// extractTarget is one character and its validated, final destination.
type extractTarget struct {
	Character *Character
	Dir       string
	Name      string
}

// extractFormState is the submitted extraction form, kept so no-JavaScript
// full-page responses can re-render the same selection and values.
type extractFormState struct {
	IDs   []string
	All   bool
	Only  string
	Out   string
	Files map[string]string
	Dirs  map[string]string
}

// characterByID returns a pointer to a character in the loaded campaign.
func (c *Campaign) characterByID(id string) *Character {
	for i := range c.Characters {
		if c.Characters[i].ID == id {
			return &c.Characters[i]
		}
	}
	return nil
}

// selectedCharacters resolves the `only`, `all`, or repeated `id` selection.
func selectedCharacters(campaign *Campaign, ids []string, all bool, only string) ([]*Character, error) {
	if only = strings.TrimSpace(only); only != "" {
		character := campaign.characterByID(only)
		if character == nil {
			return nil, fmt.Errorf("Character %q is not in the loaded campaign.", only)
		}
		return []*Character{character}, nil
	}

	if all {
		if len(campaign.Characters) == 0 {
			return nil, errNoSelection
		}
		characters := make([]*Character, len(campaign.Characters))
		for i := range campaign.Characters {
			characters[i] = &campaign.Characters[i]
		}
		return characters, nil
	}

	seen := make(map[string]struct{}, len(ids))
	characters := make([]*Character, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		character := campaign.characterByID(id)
		if character == nil {
			return nil, fmt.Errorf("Character %q is not in the loaded campaign.", id)
		}
		seen[id] = struct{}{}
		characters = append(characters, character)
	}
	if len(characters) == 0 {
		return nil, errNoSelection
	}
	return characters, nil
}

// resolveDir resolves a raw directory, defaulting to fallback, and requires an
// existing directory.
func resolveDir(raw, fallback string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		value = fallback
	}
	if strings.ContainsRune(value, 0) {
		return "", errors.New("The directory path contains a NUL byte.")
	}
	if value == "" {
		return "", errors.New("Choose an output directory.")
	}

	abs, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("%q is not a usable directory.", value)
	}
	clean := filepath.Clean(abs)

	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not an existing directory.", clean)
	}
	return clean, nil
}

// checkWritableDir probes a directory without leaving a file behind.
func checkWritableDir(dir string) error {
	probe, err := os.CreateTemp(dir, ".fgce-write-*")
	if err != nil {
		return fmt.Errorf("%s is not writable.", dir)
	}
	name := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("%s is not writable.", dir)
	}
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("%s is not writable.", dir)
	}
	return nil
}

// assignUniqueNames applies deterministic, case-insensitive `_1`, `_2`, …
// suffixes per destination directory, in document order.
func assignUniqueNames(targets []extractTarget) {
	used := make(map[string]map[string]struct{}, len(targets))
	for i := range targets {
		names := used[targets[i].Dir]
		if names == nil {
			names = make(map[string]struct{})
			used[targets[i].Dir] = names
		}

		base := targets[i].Name
		candidate := base
		if _, exists := names[strings.ToLower(candidate)]; exists {
			ext := filepath.Ext(base)
			stem := strings.TrimSuffix(base, ext)
			for n := 1; ; n++ {
				candidate = stem + "_" + strconv.Itoa(n) + ext
				if _, exists := names[strings.ToLower(candidate)]; !exists {
					break
				}
			}
		}

		names[strings.ToLower(candidate)] = struct{}{}
		targets[i].Name = candidate
	}
}

// buildExtractTargets validates every destination directory and filename before
// returning anything that can be written.
func buildExtractTargets(characters []*Character, out string, files, dirs map[string]string) ([]extractTarget, error) {
	workDir, err := os.Getwd()
	if err != nil {
		return nil, errors.New("Could not determine the working directory.")
	}

	targets := make([]extractTarget, len(characters))
	baseDir := ""
	baseResolved := false
	for i := range characters {
		raw := strings.TrimSpace(dirs[characters[i].ID])
		if raw == "" {
			if !baseResolved {
				baseDir, err = resolveDir(out, workDir)
				if err != nil {
					return nil, err
				}
				baseResolved = true
			}
			targets[i] = extractTarget{Character: characters[i], Dir: baseDir}
			continue
		}

		dir, err := resolveDir(raw, workDir)
		if err != nil {
			return nil, err
		}
		targets[i] = extractTarget{Character: characters[i], Dir: dir}
	}

	validated := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if _, ok := validated[target.Dir]; ok {
			continue
		}
		if err := checkWritableDir(target.Dir); err != nil {
			return nil, err
		}
		validated[target.Dir] = struct{}{}
	}

	for i := range targets {
		name, err := normalizeFilename(files[targets[i].Character.ID], targets[i].Character)
		if err != nil {
			return nil, fmt.Errorf("filename for %s: %w", targets[i].Character.ID, err)
		}
		targets[i].Name = name
	}
	assignUniqueNames(targets)

	return targets, nil
}

// buildDownloadTargets resolves ZIP entry names in one namespace.
func buildDownloadTargets(characters []*Character, files map[string]string) ([]extractTarget, error) {
	targets := make([]extractTarget, len(characters))
	for i := range characters {
		name, err := normalizeFilename(files[characters[i].ID], characters[i])
		if err != nil {
			return nil, fmt.Errorf("filename for %s: %w", characters[i].ID, err)
		}
		targets[i] = extractTarget{Character: characters[i], Name: name}
	}
	assignUniqueNames(targets)
	return targets, nil
}

// writeExtractTargets encodes every document before writing the first file.
func writeExtractTargets(targets []extractTarget) error {
	type file struct {
		dir  string
		name string
		data []byte
	}

	encoded := make([]file, len(targets))
	for i := range targets {
		var buf bytes.Buffer
		if err := encodeCharacter(&buf, targets[i].Character); err != nil {
			return fmt.Errorf("encoding %s: %w", targets[i].Character.ID, err)
		}
		encoded[i] = file{dir: targets[i].Dir, name: targets[i].Name, data: buf.Bytes()}
	}

	for _, output := range encoded {
		path := filepath.Join(output.dir, output.name)
		if err := os.WriteFile(path, output.data, 0o666); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// buildZip assembles the download archive in memory.
func buildZip(targets []extractTarget) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, target := range targets {
		writer, err := zw.Create(target.Name)
		if err != nil {
			return nil, fmt.Errorf("creating ZIP entry %s: %w", target.Name, err)
		}
		if err := encodeCharacter(writer, target.Character); err != nil {
			return nil, fmt.Errorf("encoding %s: %w", target.Character.ID, err)
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("closing ZIP: %w", err)
	}
	return buf.Bytes(), nil
}

func extractResult(targets []extractTarget) views.ExtractResultData {
	files := make([]views.ExtractFile, len(targets))
	for i := range targets {
		files[i] = views.ExtractFile{Dir: targets[i].Dir, Name: targets[i].Name}
	}
	return views.ExtractResultData{Count: len(targets), Files: files}
}

// handleExtract writes the selected characters using validated destinations.
func (s *server) handleExtract(w http.ResponseWriter, r *http.Request) {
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
	characters, err := selectedCharacters(campaign, state.IDs, state.All, state.Only)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	targets, err := buildExtractTargets(characters, state.Out, state.Files, state.Dirs)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	if err := writeExtractTargets(targets); err != nil {
		slog.Error("Extracting characters", "error", err)
		s.renderExtractError(w, r, campaign, state, http.StatusInternalServerError,
			"Could not write the character files. Check the server log for details.")
		return
	}

	result := extractResult(targets)
	slog.Info("Characters extracted",
		"count", len(targets),
		"files", outputPaths(targets))

	if isHTMXRequest(r) {
		renderHTML(w, r, http.StatusOK, views.ExtractResult(result))
		return
	}

	data := newLibraryData(campaign, "", views.CharacterDetailData{})
	applyExtractForm(&data, state)
	data.HasResult = true
	data.Result = result
	s.renderLibrary(w, r, http.StatusOK, data)
}

// handleDownload sends the selected characters as an in-memory ZIP.
func (s *server) handleDownload(w http.ResponseWriter, r *http.Request) {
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
	characters, err := selectedCharacters(campaign, state.IDs, state.All, state.Only)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}
	targets, err := buildDownloadTargets(characters, state.Files)
	if err != nil {
		s.renderExtractError(w, r, campaign, state, http.StatusBadRequest, err.Error())
		return
	}

	// One character downloads as raw XML: Safari auto-extracts one-entry ZIPs,
	// which makes the selection download look like it produced a stray file.
	if len(targets) == 1 {
		s.writeSingleDownload(w, r, targets[0])
		return
	}

	archive, err := buildZip(targets)
	if err != nil {
		slog.Error("Building character ZIP", "error", err)
		s.renderExtractError(w, r, campaign, state, http.StatusInternalServerError,
			"Could not build the ZIP. Check the server log for details.")
		return
	}

	slog.Info("Characters downloaded", "count", len(targets))

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="fg-characters.zip"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(archive)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(archive); err != nil {
		slog.Error("Writing character ZIP", "error", err)
	}
}

// writeSingleDownload sends one selected character as an XML attachment.
func (s *server) writeSingleDownload(w http.ResponseWriter, r *http.Request, target extractTarget) {
	s.writeXMLAttachment(w, r, target.Character, target.Name)
}

// writeXMLAttachment buffers and sends one character's filtered XML.
func (s *server) writeXMLAttachment(
	w http.ResponseWriter,
	r *http.Request,
	character *Character,
	name string,
) {
	var buf bytes.Buffer
	if err := encodeCharacter(&buf, character); err != nil {
		slog.Error("Encoding character download", "id", character.ID, "error", err)
		s.renderErrorPage(w, r, http.StatusInternalServerError,
			"Could not download character",
			"The character could not be rendered. Check the server log for details.")
		return
	}

	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	slog.Info("Character downloaded", "id", character.ID, "filename", name)

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(buf.Bytes()); err != nil {
		slog.Error("Writing character download", "error", err)
	}
}

// handleCharacterDownload sends one character's filtered XML as an attachment.
// It is a GET, so it never writes to the output directory.
func (s *server) handleCharacterDownload(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before downloading a character.")
		return
	}

	character := campaign.characterByID(r.PathValue("id"))
	if character == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"Character not found",
			"That character is not in the loaded campaign.")
		return
	}

	name, err := normalizeFilename(r.URL.Query().Get("name"), character)
	if err != nil {
		s.renderErrorPage(w, r, http.StatusBadRequest,
			"Could not download character",
			"Choose a plain .xml file name without folders, reserved names, or a trailing dot.")
		return
	}

	s.writeXMLAttachment(w, r, character, name)
}

// handleSaveDialog renders the directory/filename picker; it never writes.
func (s *server) handleSaveDialog(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before choosing an output directory.")
		return
	}

	query := r.URL.Query()
	id := strings.TrimSpace(query.Get("id"))
	character := campaign.characterByID(id)
	if character == nil {
		renderHTML(w, r, http.StatusNotFound, views.SaveDialog(views.SaveDialogData{
			ID:            id,
			CharacterName: "character",
			Error:         "Character not found.",
		}))
		return
	}

	name := strings.TrimSpace(query.Get("name"))
	if name == "" {
		name = characterFilename(character)
	}

	workDir, err := os.Getwd()
	if err != nil {
		s.renderSaveDialogError(w, r, http.StatusInternalServerError, character, name,
			"Could not determine the working directory.")
		return
	}
	dir, err := resolveDir(query.Get("dir"), workDir)
	if err != nil {
		s.renderSaveDialogError(w, r, http.StatusBadRequest, character, name,
			"Could not open that directory. Choose an existing folder.")
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		s.renderSaveDialogError(w, r, http.StatusBadRequest, character, name,
			"Could not open that directory. Choose an existing folder.")
		return
	}

	data := views.SaveDialogData{
		ID:            character.ID,
		CharacterName: characterDisplayName(character),
		Filename:      name,
		Dir:           dir,
	}
	if parent := filepath.Dir(dir); parent != dir {
		data.ParentHref = saveDialogHref(parent, name, character.ID)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		entryPath := filepath.Join(dir, entry.Name())
		data.Dirs = append(data.Dirs, views.BrowseEntry{
			Name: entry.Name(),
			Path: entryPath,
			Href: saveDialogHref(entryPath, name, character.ID),
		})
	}

	renderHTML(w, r, http.StatusOK, views.SaveDialog(data))
}

func readExtractForm(r *http.Request, characters []Character) extractFormState {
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

func (s *server) renderExtractError(
	w http.ResponseWriter,
	r *http.Request,
	campaign *Campaign,
	state extractFormState,
	status int,
	message string,
) {
	result := views.ExtractResultData{Error: message}
	if isHTMXRequest(r) {
		renderHTML(w, r, status, views.ExtractResult(result))
		return
	}

	data := newLibraryData(campaign, "", views.CharacterDetailData{})
	applyExtractForm(&data, state)
	data.HasResult = true
	data.Result = result
	s.renderLibrary(w, r, status, data)
}

func (s *server) renderSaveDialogError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	character *Character,
	filename, message string,
) {
	renderHTML(w, r, status, views.SaveDialog(views.SaveDialogData{
		ID:            character.ID,
		CharacterName: characterDisplayName(character),
		Filename:      filename,
		Error:         message,
	}))
}

func characterDisplayName(c *Character) string {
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

func outputPaths(targets []extractTarget) []string {
	paths := make([]string, len(targets))
	for i := range targets {
		paths[i] = filepath.Join(targets[i].Dir, targets[i].Name)
	}
	return paths
}
