package character

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Campaign identity errors. LoadCampaign wraps them with the concrete reason,
// so callers can branch with errors.Is while logs keep the detail.
var (
	// ErrNotCampaign reports a file that is not a Fantasy Grounds campaign
	// database: no document element, a document element other than <root>, or
	// no <charsheet>/<charsheets> section.
	ErrNotCampaign = errors.New("not a Fantasy Grounds campaign database")

	// ErrEmptyCampaign reports a campaign database with a character section
	// that contains no parsable entries.
	ErrEmptyCampaign = errors.New("campaign has no characters")
)

// Campaign is a parsed campaign database: its absolute path and its
// characters in document order. The server holds at most one per process.
type Campaign struct {
	Path       string
	Characters []Character
}

// LoadCampaign parses filename into an in-memory campaign, rejects duplicate
// character IDs, and validates that the document is a Fantasy Grounds campaign
// database before returning it.
func LoadCampaign(filename string) (*Campaign, error) {
	abs, err := filepath.Abs(filename)
	if err != nil {
		return nil, fmt.Errorf("resolving %s: %w", filename, err)
	}

	var characters []Character
	seen := make(map[string]struct{})
	info, err := parseDocument(abs, func(c *Character) error {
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
	if err := validateCampaignDocument(info); err != nil {
		return nil, fmt.Errorf("loading campaign %s: %w", abs, err)
	}

	return &Campaign{Path: abs, Characters: characters}, nil
}

// validateCampaignDocument applies the campaign identity rules: the document
// element must be <root> (name compared without a namespace), a
// <charsheet>/<charsheets> section must exist, and at least one character must
// have been visited.
func validateCampaignDocument(info documentInfo) error {
	if info.root == "" {
		return fmt.Errorf("%w: no document element", ErrNotCampaign)
	}
	if info.root != "root" {
		return fmt.Errorf("%w: document element is <%s>, want <root>",
			ErrNotCampaign, info.root)
	}
	if !info.hasSection {
		return fmt.Errorf("%w: the document has no <charsheet> or <charsheets> section",
			ErrNotCampaign)
	}
	if info.characters == 0 {
		return fmt.Errorf("%w: the <charsheet> section is empty", ErrEmptyCampaign)
	}
	return nil
}

// CampaignStem returns the case-preserving basename of a campaign file without
// its final extension: /campaigns/Curse of Strahd.xml -> "Curse of Strahd". It
// returns "" when no usable stem remains, so callers can apply their own
// fallback: the ZIP name uses "characters.zip" and default character filenames
// use "character".
func CampaignStem(path string) string {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if strings.TrimSpace(stem) == "" {
		return ""
	}
	return stem
}

// ByID returns a pointer to the character with the given ID, or nil when the
// campaign has none.
func (c *Campaign) ByID(id string) *Character {
	for i := range c.Characters {
		if c.Characters[i].ID == id {
			return &c.Characters[i]
		}
	}
	return nil
}
