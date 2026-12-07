// Package views contains the server-rendered templ components.
package views

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/a-h/templ"
)

// PageData is the input for Layout, the full-page shell.
type PageData struct {
	Title     string
	Eyebrow   string
	ActiveNav string
	Version   string
	Content   templ.Component
}

// LoaderData is the input for the campaign loader. Replacing switches the form
// into the replace flow, which discards the loaded campaign's selection and
// filename edits; Warning carries the user-facing caution.
type LoaderData struct {
	Path      string
	Error     string
	Replacing bool
	Warning   string
}

// CampaignData is the input for the campaign summary page.
type CampaignData struct {
	Path  string
	Count int
}

// BrowseEntry is one directory or campaign file in the server-side browser.
type BrowseEntry struct {
	Name string
	Path string
	Href string
}

// BrowseData is the input for the server-side file browser.
type BrowseData struct {
	Path       string
	ParentHref string
	Dirs       []BrowseEntry
	Files      []BrowseEntry
	Error      string
	Replacing  bool
}

// CharacterClass is the list/preview view of one parsed class.
type CharacterClass struct {
	Name  string
	Level string
}

// CharacterItem is the list representation of a character.
type CharacterItem struct {
	ID             string
	Name           string
	Level          string
	Classes        []CharacterClass
	Selected       bool
	Filename       string
	Dir            string
	SaveDialogHref string
}

// CharacterDetailData is the input for the preview panel.
type CharacterDetailData struct {
	Character         CharacterItem
	ProfBonus         int
	Abilities         []CharacterAbility
	Skills            []CharacterSkill
	ExperienceCurrent *int
	ExperienceNeeded  *int
	XML               string
	DownloadHref      string
}

// CharacterAbility is one ability modifier shown in the preview.
type CharacterAbility struct {
	Label string
	Bonus int
}

// CharacterSkill is one computed skill shown in the preview.
type CharacterSkill struct {
	Name  string
	Total int
	Prof  int
}

// skillProficiencyLabel names the proficiency marker that accompanies the
// visual marker, so the level is never conveyed by color alone.
func skillProficiencyLabel(prof int) string {
	switch prof {
	case 1:
		return "proficient"
	case 2:
		return "expertise"
	default:
		return ""
	}
}

var abilityOrder = []struct {
	key   string
	label string
}{
	{"strength", "STR"},
	{"dexterity", "DEX"},
	{"constitution", "CON"},
	{"intelligence", "INT"},
	{"wisdom", "WIS"},
	{"charisma", "CHA"},
}

// CharacterAbilities maps parsed ability bonuses into the standard STR–CHA
// order, skipping abilities the character does not define.
func CharacterAbilities(bonuses map[string]int) []CharacterAbility {
	abilities := make([]CharacterAbility, 0, len(abilityOrder))
	for _, ability := range abilityOrder {
		if bonus, ok := bonuses[ability.key]; ok {
			abilities = append(abilities, CharacterAbility{
				Label: ability.label,
				Bonus: bonus,
			})
		}
	}
	return abilities
}

// ExtractFile is one resolved output file in the extraction result.
type ExtractFile struct {
	Dir  string
	Name string
}

// ExtractResultData is the input for the extraction result fragment.
type ExtractResultData struct {
	Error string
	Count int
	Files []ExtractFile
}

// SaveDialogData is the input for the per-character save dialog fragment.
type SaveDialogData struct {
	ID            string
	CharacterName string
	Filename      string
	Dir           string
	ParentHref    string
	Dirs          []BrowseEntry
	Error         string
}

// OutputDialogData is the input for the global output-directory picker. It
// lists directories only and never chooses a filename.
type OutputDialogData struct {
	Dir           string
	ParentHref    string
	Dirs          []BrowseEntry
	AutofocusHref string
	Error         string
}

// LibraryData is the loaded-campaign page: list plus selected preview.
type LibraryData struct {
	CampaignPath string
	CampaignStem string
	Characters   []CharacterItem
	SelectedID   string
	Detail       CharacterDetailData
	OutputDir    string
	ZipFilename  string
	HasResult    bool
	Result       ExtractResultData
	BulkPattern  string
	BulkError    string
}

// BulkRenameData is the input for the bulk filename-pattern dialog.
type BulkRenameData struct {
	DefaultPattern string
	CampaignStem   string
	Pattern        string
}

// DefaultBulkPattern is the pattern the bulk-rename dialog starts with.
const DefaultBulkPattern = "{campaign}_{id}_{level}"

// bulkPattern returns the pattern field value, falling back to the default
// after a normal page render.
func bulkPattern(data BulkRenameData) string {
	if pattern := strings.TrimSpace(data.Pattern); pattern != "" {
		return pattern
	}
	return data.DefaultPattern
}

// characterSummary renders a short, plural-aware count.
func characterSummary(n int) string {
	if n == 1 {
		return "1 character"
	}
	return fmt.Sprintf("%d characters", n)
}

// displayName falls back to the ID when the character has no name.
func displayName(c CharacterItem) string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	return c.ID
}

// signedBonus renders a numeric bonus with an explicit sign, so +2, 0, and -1
// read as +2, +0, and -1.
func signedBonus(n int) string {
	return fmt.Sprintf("%+d", n)
}

// formatNumber renders an integer with thousands separators.
func formatNumber(n int) string {
	raw := strconv.Itoa(n)
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign = "-"
		raw = raw[1:]
	}
	for i := len(raw) - 3; i > 0; i -= 3 {
		raw = raw[:i] + "," + raw[i:]
	}
	return sign + raw
}

// levelLabel renders the list/detail level badge text.
func levelLabel(level string) string {
	level = strings.TrimSpace(level)
	if level == "" {
		level = "0"
	}
	return "Level " + level
}

// classSummary joins usable classes as "Name Level" in document order. An
// entry needs both a name and a level to be shown; otherwise it is skipped.
func classSummary(classes []CharacterClass) string {
	parts := make([]string, 0, len(classes))
	for _, class := range classes {
		name := strings.TrimSpace(class.Name)
		level := strings.TrimSpace(class.Level)
		if name == "" || level == "" {
			continue
		}
		parts = append(parts, name+" "+level)
	}
	return strings.Join(parts, " / ")
}

// classBadge renders the class summary, falling back to the total level when
// the character has no usable class entries.
func classBadge(classes []CharacterClass, level string) string {
	if summary := classSummary(classes); summary != "" {
		return summary
	}
	return levelLabel(level)
}

// characterSearch builds the lowercased haystack for the client-side filter:
// display name, ID, and class summary.
func characterSearch(c CharacterItem) string {
	parts := []string{displayName(c), c.ID, classSummary(c.Classes)}
	return strings.ToLower(strings.Join(parts, " "))
}

// classLabel names the preview metadata row for the class summary.
func classLabel(classes []CharacterClass) string {
	if classSummary(classes) == "" {
		return "Level"
	}
	return "Class"
}
