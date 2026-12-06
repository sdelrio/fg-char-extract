// Package views contains the server-rendered templ components.
package views

import (
	"fmt"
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

// LoaderData is the input for the empty-state campaign loader.
type LoaderData struct {
	Path  string
	Error string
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
	Character    CharacterItem
	ProfBonus    int
	XML          string
	DownloadHref string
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

// LibraryData is the loaded-campaign page: list plus selected preview.
type LibraryData struct {
	CampaignPath string
	Characters   []CharacterItem
	SelectedID   string
	Detail       CharacterDetailData
	OutputDir    string
	ZipFilename  string
	HasResult    bool
	Result       ExtractResultData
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

// classLabel names the preview metadata row for the class summary.
func classLabel(classes []CharacterClass) string {
	if classSummary(classes) == "" {
		return "Level"
	}
	return "Class"
}
