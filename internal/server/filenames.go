package server

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/sdelrio/fg-char-extract/internal/character"
	"github.com/sdelrio/fg-char-extract/internal/extract"
	"github.com/sdelrio/fg-char-extract/internal/views"
)

// handleBulkRename applies a filename pattern to the posted selection and
// re-renders the library with the new names. It never writes files.
func (s *Server) handleBulkRename(w http.ResponseWriter, r *http.Request) {
	campaign := s.Campaign()
	if campaign == nil {
		s.renderErrorPage(w, r, http.StatusNotFound,
			"No campaign",
			"Load a campaign before renaming characters.")
		return
	}

	if err := r.ParseForm(); err != nil {
		s.renderBulkRename(w, r, campaign, extractFormState{},
			http.StatusBadRequest, "Could not read the form. Try again.")
		return
	}

	state := readExtractForm(r, campaign.Characters)
	state.Pattern = r.FormValue("pattern")
	state.Preview = strings.TrimSpace(r.FormValue("preview"))

	selected, err := extract.Select(campaign, state.IDs, false, "")
	if err != nil {
		s.renderBulkRename(w, r, campaign, state,
			http.StatusBadRequest, err.Error())
		return
	}

	campaignBase := character.CampaignStem(campaign.Path)
	renamed := make(map[string]string, len(selected))
	for _, c := range selected {
		name, err := character.FilenameFromPattern(state.Pattern, campaignBase, c)
		if err != nil {
			s.renderBulkRename(w, r, campaign, state, http.StatusBadRequest,
				fmt.Sprintf("%s: %v", characterDisplayName(c), err))
			return
		}
		renamed[c.ID] = name
	}
	for id, name := range renamed {
		state.Files[id] = name
	}

	s.renderBulkRename(w, r, campaign, state, http.StatusOK, "")
}

// renderBulkRename re-renders the library with the posted selection, edits,
// directories, output directory, and preview. message is shown as an alert.
func (s *Server) renderBulkRename(
	w http.ResponseWriter,
	r *http.Request,
	campaign *character.Campaign,
	state extractFormState,
	status int,
	message string,
) {
	campaignBase := character.CampaignStem(campaign.Path)

	detail := views.CharacterDetailData{}
	if id := state.Preview; id != "" {
		if c := campaign.ByID(id); c != nil {
			rendered, err := characterDetail(c, campaignBase, state.Files[id])
			if err != nil {
				s.log.Error().Str("id", c.ID).Err(err).Msg("Encoding character preview")
				s.renderErrorPage(w, r, http.StatusInternalServerError,
					"Could not render character",
					"The character could not be rendered. Check the server log for details.")
				return
			}
			detail = rendered
		}
	}

	data := newLibraryData(campaign, state.Preview, detail)
	applyExtractForm(&data, state)
	data.BulkPattern = state.Pattern
	data.BulkError = message
	s.renderLibrary(w, r, status, data)
}
