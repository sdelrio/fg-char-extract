package views

import (
	"strings"
	"testing"
)

func TestCharacterListRendersFilterToolbar(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{
		{
			ID:    "id-1",
			Name:  "Alice",
			Level: "7",
			Classes: []CharacterClass{
				{Name: "Barbarian", Level: "4"},
				{Name: "Wizard", Level: "3"},
			},
		},
		{ID: "id-2", Name: "Bob", Level: "3"},
	}, ""))

	for _, want := range []string{
		`<label class="fgce-label" for="character-filter">Filter characters</label>`,
		`id="character-filter"`,
		`type="search"`,
		`placeholder="Name, ID, or class"`,
		`role="status"`,
		`aria-live="polite"`,
		`data-character-status`,
		`data-select-shown`,
		">Select shown</button>",
		`data-clear-selection`,
		">Clear</button>",
		`data-character-empty`,
		"No characters match",
		`data-clear-filter`,
		">Clear filter</button>",
		`data-search="alice id-1 barbarian 4 / wizard 3"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("character list missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "selected ·") {
		t.Error("server-rendered list shows a stale selection count")
	}
}

func TestCharacterListFilterIsProgressiveEnhancement(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{
		{ID: "id-1", Name: "Alice", Level: "3"},
		{ID: "id-2", Name: "Bob", Level: "5"},
	}, ""))

	for _, want := range []string{
		`class="fgce-character-toolbar fgce-js-only"`,
		`class="fgce-helper fgce-filter-status fgce-js-only"`,
		`class="fgce-character-empty fgce-js-only"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("filter markup missing the JavaScript-only hook %q: %s", want, body)
		}
	}
}

func TestCharacterListHidesRosterToolsForFewerThanTwoRows(t *testing.T) {
	tests := []struct {
		name       string
		characters []CharacterItem
	}{
		{name: "zero rows"},
		{name: "one row", characters: []CharacterItem{{ID: "id-1", Name: "Alice", Level: "3"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := render(t, CharacterList(tt.characters, ""))

			for _, unwanted := range []string{
				"fgce-character-toolbar",
				"character-filter",
				"Filter characters",
				"Select shown",
				"data-character-status",
				"data-character-empty",
				"No characters match",
				"character-sort",
				"Sort characters",
			} {
				if strings.Contains(body, unwanted) {
					t.Errorf("small roster still renders tool markup %q: %s", unwanted, body)
				}
			}
		})
	}
}

func TestCharacterSearch(t *testing.T) {
	got := characterSearch(CharacterItem{
		ID:    "id-1",
		Name:  "Alice",
		Level: "7",
		Classes: []CharacterClass{
			{Name: "Barbarian", Level: "4"},
			{Name: "Wizard", Level: "3"},
		},
	})
	want := "alice id-1 barbarian 4 / wizard 3"
	if got != want {
		t.Errorf("characterSearch() = %q, want %q", got, want)
	}
}

func TestLibraryExplainsExtractAll(t *testing.T) {
	body := render(t, Library(LibraryData{}))

	want := `title="Extracts every character in the loaded campaign, ignoring the filter and selection."`
	if !strings.Contains(body, want) {
		t.Errorf("Extract all is missing its campaign-wide title: %s", body)
	}
}
