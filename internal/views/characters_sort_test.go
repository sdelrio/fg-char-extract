package views

import (
	"strings"
	"testing"
)

func TestCharacterListRendersSortControl(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{
		{ID: "id-1", Name: "Alice", Level: "7"},
		{ID: "id-2", Name: "Bob", Level: "3"},
	}, ""))

	for _, want := range []string{
		`<label class="fgce-label" for="character-sort">Sort characters</label>`,
		`id="character-sort"`,
		`data-character-sort`,
		`aria-describedby="character-sort-note"`,
		`<option value="document">Document order</option>`,
		`<option value="name">Name A–Z</option>`,
		`<option value="name-desc">Name Z–A</option>`,
		`<option value="level-desc">Level high→low</option>`,
		`<option value="level-asc">Level low→high</option>`,
		`<option value="class">Class A–Z</option>`,
		`id="character-sort-note"`,
		"Sorting changes display order only; reloading restores document order.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("character list missing sort markup %q: %s", want, body)
		}
	}
	if strings.Contains(body, " disabled") {
		t.Error("sort control is disabled for a two-row roster")
	}
}

func TestCharacterListHidesSortForSingleRow(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{
		{ID: "id-1", Name: "Alice", Level: "7"},
	}, ""))

	for _, unwanted := range []string{
		"character-sort",
		"Sort characters",
		"character-sort-note",
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("single-row roster still renders sort markup %q: %s", unwanted, body)
		}
	}
}

func TestCharacterListRendersSortKeys(t *testing.T) {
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
		`data-sort-name="Alice"`,
		`data-sort-id="id-1"`,
		`data-sort-level="7"`,
		`data-sort-class="Barbarian 4 / Wizard 3"`,
		`data-sort-name="Bob"`,
		`data-sort-id="id-2"`,
		`data-sort-level="3"`,
		`data-sort-class="Level 3"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("character list missing sort key %q: %s", want, body)
		}
	}
}
