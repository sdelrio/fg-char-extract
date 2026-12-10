package views

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// renderWithChild renders a component that reads { children... } with the
// supplied child content, mirroring the templ call-site syntax.
func renderWithChild(t *testing.T, child, parent templ.Component) string {
	t.Helper()

	var buf bytes.Buffer
	ctx := templ.WithChildren(context.Background(), child)
	if err := parent.Render(ctx, &buf); err != nil {
		t.Fatalf("Render() failed: %v", err)
	}
	return buf.String()
}

func TestButtonVariants(t *testing.T) {
	tests := []struct {
		name    string
		variant ButtonVariant
		want    string
	}{
		{"primary", ButtonPrimary, `class="fgce-button fgce-button--primary"`},
		{"secondary", ButtonSecondary, `class="fgce-button fgce-button--secondary"`},
		{"green", ButtonGreen, `class="fgce-button fgce-button--green"`},
		{"zero value falls back to secondary", "", `class="fgce-button fgce-button--secondary"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := render(t, Button(ButtonData{Label: "Go", Variant: tt.variant}))

			if !strings.HasPrefix(body, "<button ") {
				t.Errorf("button does not start with <button: %s", body)
			}
			if !strings.Contains(body, tt.want) {
				t.Errorf("button missing %q: %s", tt.want, body)
			}
			if !strings.Contains(body, ">Go</button>") {
				t.Errorf("button missing its label: %s", body)
			}
			if strings.Contains(body, "type=") {
				t.Errorf("button with an empty Type renders type: %s", body)
			}
		})
	}
}

func TestButtonRendersTypeDisabledAndAttrs(t *testing.T) {
	body := render(t, Button(ButtonData{
		Label:    "Extract selected",
		Variant:  ButtonPrimary,
		Type:     "submit",
		Class:    "fgce-js-only",
		Disabled: true,
		Attrs: templ.Attributes{
			"hx-post":       "/extract",
			"data-role":     "extract",
			"aria-haspopup": "dialog",
		},
	}))

	for _, want := range []string{
		`class="fgce-button fgce-button--primary fgce-js-only"`,
		`type="submit"`,
		`disabled`,
		`hx-post="/extract"`,
		`data-role="extract"`,
		`aria-haspopup="dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("button missing %q: %s", want, body)
		}
	}
}

func TestButtonOmitsDisabledWhenFalse(t *testing.T) {
	body := render(t, Button(ButtonData{Label: "Go", Variant: ButtonSecondary, Type: "button"}))

	if strings.Contains(body, "disabled") {
		t.Errorf("enabled button renders disabled: %s", body)
	}
}

func TestLinkButtonKeepsAttrsAndSanitizesHref(t *testing.T) {
	body := render(t, LinkButton(LinkButtonData{
		Label:   "Download XML",
		Variant: ButtonGreen,
		Href:    "javascript:alert(1)",
		Attrs: templ.Attributes{
			"download":   "alice.xml",
			"aria-label": "Download Alice XML",
		},
	}))

	for _, want := range []string{
		`class="fgce-button fgce-button--green"`,
		`href="about:invalid#TemplFailedSanitizationURL"`,
		`download="alice.xml"`,
		`aria-label="Download Alice XML"`,
		">Download XML</a>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("link button missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "javascript:") {
		t.Errorf("link button kept an unsafe href: %s", body)
	}
}

func TestPanelRendersClassesTitleAndChildren(t *testing.T) {
	body := renderWithChild(t, templ.Raw("<p>child body</p>"), Panel(PanelData{
		Class:   "fgce-loader",
		Title:   "Load a Campaign",
		TitleID: "loader-title",
		Attrs:   templ.Attributes{"aria-labelledby": "loader-title"},
	}))

	for _, want := range []string{
		`<section class="fgce-panel fgce-loader"`,
		`aria-labelledby="loader-title"`,
		`<h2 id="loader-title" class="fgce-panel-title">Load a Campaign</h2>`,
		`<p>child body</p>`,
		`</section>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("panel missing %q: %s", want, body)
		}
	}
}

func TestArticlePanelRendersArticleAndChildren(t *testing.T) {
	body := renderWithChild(t, templ.Raw("<p>detail body</p>"), ArticlePanel(PanelData{
		Class:   "fgce-detail-panel",
		Title:   "Alice",
		TitleID: "detail-title",
	}))

	for _, want := range []string{
		`<article class="fgce-panel fgce-detail-panel"`,
		`<h2 id="detail-title" class="fgce-panel-title">Alice</h2>`,
		`<p>detail body</p>`,
		`</article>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("article panel missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "<section") {
		t.Errorf("article panel rendered a section: %s", body)
	}
}

func TestPanelOmitsHeadingWithoutTitle(t *testing.T) {
	body := renderWithChild(t, templ.Raw("<p>list body</p>"), Panel(PanelData{Class: "fgce-library-list"}))

	if strings.Contains(body, "fgce-panel-title") {
		t.Errorf("untitled panel rendered a heading: %s", body)
	}
	if !strings.Contains(body, `<p>list body</p>`) {
		t.Errorf("untitled panel dropped its children: %s", body)
	}
}

func TestHelperRendersClassIDAttrsAndChildren(t *testing.T) {
	body := renderWithChild(t, templ.Raw("Current directory: <code>/tmp/work</code>"), Helper(HelperData{
		ID:    "download-note",
		Class: "fgce-filter-status fgce-js-only",
		Attrs: templ.Attributes{"role": "status", "aria-live": "polite"},
	}))

	for _, want := range []string{
		`class="fgce-helper fgce-filter-status fgce-js-only"`,
		`id="download-note"`,
		`role="status"`,
		`aria-live="polite"`,
		`Current directory: <code>/tmp/work</code>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("helper missing %q: %s", want, body)
		}
	}
}

func TestHelperWithoutDataRendersBareParagraph(t *testing.T) {
	body := renderWithChild(t, templ.Raw("No campaign loaded."), Helper(HelperData{}))

	if !strings.Contains(body, `<p class="fgce-helper">No campaign loaded.</p>`) {
		t.Errorf("bare helper rendered unexpected markup: %s", body)
	}
}

func TestSubheading(t *testing.T) {
	body := render(t, Subheading("", "Abilities"))

	if body != `<h3 class="fgce-subheading">Abilities</h3>` {
		t.Errorf("subheading = %q", body)
	}
}

func TestEmptyPanelRendersSharedShell(t *testing.T) {
	body := render(t, EmptyPanel("detail-empty-title", "Preview", "Select a character to preview the sheet."))

	for _, want := range []string{
		`<section class="fgce-panel fgce-detail-panel fgce-empty" aria-labelledby="detail-empty-title"`,
		`<h2 id="detail-empty-title" class="fgce-panel-title">Preview</h2>`,
		`<p class="fgce-helper">Select a character to preview the sheet.</p>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("empty panel missing %q: %s", want, body)
		}
	}
}

func TestInputRendersDefaultsAndOmitsEmptyAttributes(t *testing.T) {
	body := render(t, Input(InputData{
		ID:          "character-filter",
		Type:        "search",
		Placeholder: "Name, ID, or class",
		Class:       "fgce-search",
		Attrs:       templ.Attributes{"data-character-filter": true},
	}))

	for _, want := range []string{
		`class="fgce-input fgce-search"`,
		`id="character-filter"`,
		`type="search"`,
		`placeholder="Name, ID, or class"`,
		`autocomplete="off"`,
		`spellcheck="false"`,
		`data-character-filter`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("input missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, `name=`) {
		t.Errorf("input with an empty Name rendered name: %s", body)
	}
	if strings.Contains(body, `value=`) {
		t.Errorf("input with an empty Value rendered value: %s", body)
	}
}

func TestInputRendersNameValueAndAttrs(t *testing.T) {
	body := render(t, Input(InputData{
		ID:    "output-dir",
		Name:  "out",
		Type:  "text",
		Value: "/tmp/out",
		Attrs: templ.Attributes{"data-autofocus": true, "hx-get": "/output-dialog"},
	}))

	for _, want := range []string{
		`class="fgce-input"`,
		`name="out"`,
		`value="/tmp/out"`,
		`data-autofocus`,
		`hx-get="/output-dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("input missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "placeholder=") {
		t.Errorf("input with an empty Placeholder rendered placeholder: %s", body)
	}
}

func TestHiddenInputRendersNameValueAndAttrs(t *testing.T) {
	body := render(t, HiddenInput(HiddenInputData{
		Name:  "dir_id-1",
		Value: "/tmp/out",
		Attrs: templ.Attributes{"data-dir-input": true},
	}))

	want := `<input type="hidden" name="dir_id-1" value="/tmp/out" data-dir-input>`
	if body != want {
		t.Errorf("hidden input = %q, want %q", body, want)
	}
}

func TestFieldWrapsChildren(t *testing.T) {
	body := renderWithChild(t, templ.Raw("<p>field body</p>"), Field("fgce-dialog-file"))

	for _, want := range []string{`<div class="fgce-dialog-file">`, `<p>field body</p>`, `</div>`} {
		if !strings.Contains(body, want) {
			t.Errorf("field missing %q: %s", want, body)
		}
	}
}

func TestLabelAndSrLabel(t *testing.T) {
	label := render(t, Label("output-dir", "Output directory"))
	if label != `<label class="fgce-label" for="output-dir">Output directory</label>` {
		t.Errorf("label = %q", label)
	}

	sr := renderWithChild(t, templ.Raw("Select Alice"), SrLabel("select-id-1"))
	if sr != `<label class="fgce-sr-only" for="select-id-1">Select Alice</label>` {
		t.Errorf("sr-only label = %q", sr)
	}
}

func TestStatusItemRendersCodeAndValueClass(t *testing.T) {
	tests := []struct {
		name string
		data StatusItemData
		want []string
		deny []string
	}{
		{
			name: "plain value",
			data: StatusItemData{Label: "PROF", Value: "+2"},
			want: []string{`<dt>PROF</dt>`, `<dd>+2</dd>`},
			deny: []string{"<code>", "fgce-xp-value"},
		},
		{
			name: "code value",
			data: StatusItemData{Label: "ID", Value: "id-1", Code: true},
			want: []string{`<dt>ID</dt>`, `<dd><code>id-1</code></dd>`},
			deny: []string{"fgce-xp-value"},
		},
		{
			name: "classed code value",
			data: StatusItemData{Label: "Path", Value: "/tmp/db.xml", Code: true, ValueClass: "fgce-xp-value"},
			want: []string{`<dt>Path</dt>`, `<dd class="fgce-xp-value"><code>/tmp/db.xml</code></dd>`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := render(t, StatusItem(tt.data))
			for _, want := range tt.want {
				if !strings.Contains(body, want) {
					t.Errorf("status item missing %q: %s", want, body)
				}
			}
			for _, deny := range tt.deny {
				if strings.Contains(body, deny) {
					t.Errorf("status item contains %q: %s", deny, body)
				}
			}
		})
	}
}

func TestStatusListRendersDescriptionList(t *testing.T) {
	body := renderWithChild(t,
		StatusItem(StatusItemData{Label: "Characters", Value: "3 characters"}),
		StatusList(),
	)

	if !strings.Contains(body, `<dl class="fgce-status">`) {
		t.Errorf("status list missing the description list: %s", body)
	}
	if !strings.Contains(body, `<dt>Characters</dt><dd>3 characters</dd>`) {
		t.Errorf("status list dropped its items: %s", body)
	}
}

func TestAbilityCells(t *testing.T) {
	body := render(t, AbilityCells([]CharacterAbility{
		{Label: "STR", Bonus: 3},
		{Label: "CHA", Bonus: -1},
	}))

	for _, want := range []string{
		`<dl class="fgce-abilities">`,
		`<div class="fgce-ability">`,
		`<dt>STR</dt>`,
		`<dd>+3</dd>`,
		`<dt>CHA</dt>`,
		`<dd>-1</dd>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("ability cells missing %q: %s", want, body)
		}
	}
}

func TestSkillList(t *testing.T) {
	body := render(t, SkillList([]CharacterSkill{
		{Name: "Perception", Total: 2, Prof: 1},
		{Name: "Arcana", Total: 7, Prof: 2},
		{Name: "Stealth", Total: 0, Prof: 0},
	}))

	for _, want := range []string{
		`<ul class="fgce-skills">`,
		`<li class="fgce-skill">`,
		`<span class="fgce-skill-total">+2</span>`,
		`<span class="fgce-skill-name">Perception</span>`,
		`<span class="fgce-skill-marker" aria-hidden="true">◆</span>`,
		`<span class="fgce-sr-only">proficient</span>`,
		`<span class="fgce-sr-only">expertise</span>`,
		`<span class="fgce-skill-name">Stealth</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("skill list missing %q: %s", want, body)
		}
	}
	if got := strings.Count(body, "fgce-skill-marker"); got != 2 {
		t.Errorf("skill markers = %d, want 2", got)
	}
}

func TestDirectoryListRendersPlainLinksWithoutTarget(t *testing.T) {
	body := render(t, DirectoryList(DirectoryListData{
		ParentHref: "/browse?path=%2Ftmp",
		Dirs: []BrowseEntry{
			{Name: "a&b", Href: "/browse?path=%2Ftmp%2Fa%26b"},
		},
	}))

	for _, want := range []string{
		`<ul class="fgce-browser-list">`,
		`<a class="fgce-browse-row" href="/browse?path=%2Ftmp">↑ Parent directory</a>`,
		`<a class="fgce-browse-row" href="/browse?path=%2Ftmp%2Fa%26b">a&amp;b/</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("directory list missing %q: %s", want, body)
		}
	}
	for _, unwanted := range []string{"hx-get", "hx-target", "hx-swap", "data-autofocus"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("plain directory list contains %q: %s", unwanted, body)
		}
	}
}

func TestDirectoryListRendersHTMXLinksAndSingleAutofocus(t *testing.T) {
	body := render(t, DirectoryList(DirectoryListData{
		ParentHref: "/output-dialog?dir=parent",
		Dirs: []BrowseEntry{
			{Name: "work", Href: "/output-dialog?dir=work"},
		},
		Target:        "#output-dialog",
		AutofocusHref: "/output-dialog?dir=work",
	}))

	for _, want := range []string{
		`href="/output-dialog?dir=parent"`,
		`hx-get="/output-dialog?dir=parent"`,
		`hx-target="#output-dialog"`,
		`hx-swap="innerHTML"`,
		`hx-get="/output-dialog?dir=work"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("htmx directory list missing %q: %s", want, body)
		}
	}
	if got := strings.Count(body, "data-autofocus"); got != 1 {
		t.Fatalf("data-autofocus count = %d, want 1: %s", got, body)
	}
	workIndex := strings.Index(body, `hx-get="/output-dialog?dir=work"`)
	autofocusIndex := strings.Index(body, "data-autofocus")
	if autofocusIndex < workIndex {
		t.Errorf("data-autofocus is not on the matching href: %s", body)
	}
}

func TestDialogRendersShellAndChildren(t *testing.T) {
	body := renderWithChild(t, templ.Raw("<p>dialog body</p>"), Dialog("bulk-rename-dialog", "bulk-rename-title"))

	for _, want := range []string{
		`<dialog id="bulk-rename-dialog" class="fgce-dialog" aria-labelledby="bulk-rename-title">`,
		`<p>dialog body</p>`,
		`</dialog>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("dialog missing %q: %s", want, body)
		}
	}
}

func TestNavLinkMarksActivePage(t *testing.T) {
	active := render(t, NavLink(NavLinkData{Href: "/campaign", Label: "Campaign", Active: true}))
	if active != `<a href="/campaign" aria-current="page">Campaign</a>` {
		t.Errorf("active nav link = %q", active)
	}

	inactive := render(t, NavLink(NavLinkData{Href: "/", Label: "Characters"}))
	if inactive != `<a href="/">Characters</a>` {
		t.Errorf("inactive nav link = %q", inactive)
	}
}

func TestMainNavRendersAllLinks(t *testing.T) {
	body := render(t, MainNav("characters"))

	for _, want := range []string{
		`href="/campaign"`,
		`href="/"`,
		`href="https://sdelrio.github.io/fg-char-extract/"`,
		`href="https://github.com/sdelrio/fg-char-extract"`,
		`aria-current="page"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("main nav missing %q: %s", want, body)
		}
	}
	if got := strings.Count(body, `aria-current="page"`); got != 1 {
		t.Errorf("active markers = %d, want 1: %s", got, body)
	}
}

func TestLayoutMarksActiveNavInBothCopies(t *testing.T) {
	body := render(t, Layout(PageData{Title: "Characters", ActiveNav: "characters"}))

	if got := strings.Count(body, `aria-current="page"`); got != 2 {
		t.Errorf("active nav markers = %d, want 2 (desktop and mobile): %s", got, body)
	}
}

func TestCharacterRowPreservesRosterHooks(t *testing.T) {
	body := render(t, CharacterRow(CharacterItem{
		ID:             "id-1",
		Name:           "Alice",
		Level:          "7",
		Classes:        []CharacterClass{{Name: "Barbarian", Level: "4"}, {Name: "Wizard", Level: "3"}},
		Selected:       true,
		Filename:       "alice.xml",
		Dir:            "/tmp/out",
		SaveDialogHref: "/save-dialog?id=id-1",
	}, "id-1"))

	for _, want := range []string{
		`class="fgce-character-row"`,
		`data-character-row="id-1"`,
		`data-search="alice id-1 barbarian 4 / wizard 3"`,
		`data-sort-name="Alice"`,
		`data-sort-id="id-1"`,
		`data-sort-level="7"`,
		`data-sort-class="Barbarian 4 / Wizard 3"`,
		`aria-current="true"`,
		`type="checkbox"`,
		`id="select-id-1"`,
		`name="id"`,
		`value="id-1"`,
		`checked`,
		`for="select-id-1"`,
		`Select Alice`,
		`class="fgce-character-link"`,
		`href="/characters/id-1"`,
		`hx-get="/characters/id-1"`,
		`hx-target="#detail"`,
		`hx-swap="innerMorph"`,
		`for="file-id-1"`,
		`Filename for Alice`,
		`name="file_id-1"`,
		`value="alice.xml"`,
		`data-filename-input`,
		`name="dir_id-1"`,
		`value="/tmp/out"`,
		`data-dir-input`,
		`data-save-dialog="id-1"`,
		`hx-get="/save-dialog?id=id-1"`,
		`hx-target="#save-dialog"`,
		`aria-haspopup="dialog"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("character row missing %q: %s", want, body)
		}
	}
}

func TestCharacterRowOmitsActiveMarkerAndCheckboxWhenUnselected(t *testing.T) {
	body := render(t, CharacterRow(CharacterItem{
		ID:             "id-1",
		Name:           "Alice",
		Level:          "3",
		SaveDialogHref: "/save-dialog?id=id-1",
	}, "id-2"))

	if strings.Contains(body, `aria-current=`) {
		t.Errorf("unselected row carries an active marker: %s", body)
	}
	if strings.Contains(body, "checked") {
		t.Errorf("unselected row is checked: %s", body)
	}
}

func TestCharacterLinkRendersNameLevelAndID(t *testing.T) {
	body := render(t, CharacterLink(CharacterItem{ID: "id-1", Name: "Alice", Level: "3"}))

	for _, want := range []string{
		`class="fgce-character-link"`,
		`<span class="fgce-character-name">Alice</span>`,
		`<span class="fgce-level-badge" title="Level 3">Level 3</span>`,
		`<span class="fgce-character-id">id-1</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("character link missing %q: %s", want, body)
		}
	}
}

func TestFilenameFieldPreservesSaveDialogInputs(t *testing.T) {
	body := render(t, FilenameField(CharacterItem{
		ID:       "id-1",
		Name:     "Alice",
		Filename: "alice.xml",
	}))

	for _, want := range []string{
		`id="file-id-1"`,
		`name="file_id-1"`,
		`value="alice.xml"`,
		`data-filename-input`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("filename field missing %q: %s", want, body)
		}
	}
}
