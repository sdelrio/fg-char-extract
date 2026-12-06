package character

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Campaign is a parsed campaign database: its absolute path and its
// characters in document order. The server holds at most one per process.
type Campaign struct {
	Path       string
	Characters []Character
}

// LoadCampaign parses filename into an in-memory campaign and rejects
// duplicate character IDs.
func LoadCampaign(filename string) (*Campaign, error) {
	abs, err := filepath.Abs(filename)
	if err != nil {
		return nil, fmt.Errorf("resolving %s: %w", filename, err)
	}

	var characters []Character
	seen := make(map[string]struct{})
	err = Parse(abs, func(c *Character) error {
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
