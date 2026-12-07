package views

import (
	"bytes"
	"context"
	"io"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func render(t *testing.T, component interface {
	Render(context.Context, io.Writer) error
}) string {
	t.Helper()

	var buf bytes.Buffer
	if err := component.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render() failed: %v", err)
	}
	return buf.String()
}

func TestCharacterDetailEscapesXML(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Bob & Sue", Level: "3"},
		ProfBonus: 2,
		XML:       `<id-1><name>Bob &amp; Sue</name><notes><script>alert(1)</script></notes></id-1>`,
	}))

	for _, want := range []string{
		"Bob &amp; Sue",
		"&lt;script&gt;alert(1)&lt;/script&gt;",
		"<dt>PROF</dt>",
		`<details class="fgce-disclosure">`,
		"<summary>Filtered XML</summary>",
		`<code class="language-xml">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail fragment missing %q", want)
		}
	}
	if strings.Contains(body, "<details class=\"fgce-disclosure\" open") {
		t.Error("filtered XML disclosure should be closed by default")
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("detail fragment renders XML as live markup")
	}
	if strings.Contains(body, "Proficiency bonus") {
		t.Error("detail fragment still shows the long proficiency label")
	}
}

func TestCharacterDetailShowsSignedProfBonus(t *testing.T) {
	tests := []struct {
		name  string
		bonus int
		want  string
	}{
		{"positive", 2, `<dt>PROF</dt>\s*<dd>\+2</dd>`},
		{"negative", -1, `<dt>PROF</dt>\s*<dd>-1</dd>`},
		{"zero", 0, `<dt>PROF</dt>\s*<dd>\+0</dd>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := render(t, CharacterDetail(CharacterDetailData{
				Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
				ProfBonus: tt.bonus,
			}))

			if !regexp.MustCompile(tt.want).MatchString(body) {
				t.Errorf("detail missing %q: %s", tt.want, body)
			}
		})
	}
}

func TestSignedBonus(t *testing.T) {
	tests := []struct {
		bonus int
		want  string
	}{
		{2, "+2"},
		{10, "+10"},
		{0, "+0"},
		{-1, "-1"},
		{-12, "-12"},
	}

	for _, tt := range tests {
		if got := signedBonus(tt.bonus); got != tt.want {
			t.Errorf("signedBonus(%d) = %q, want %q", tt.bonus, got, tt.want)
		}
	}
}

func TestLibraryShowsCampaignZipFilename(t *testing.T) {
	body := render(t, Library(LibraryData{
		CampaignPath: "/campaigns/db.xml",
		ZipFilename:  "db-characters.zip",
	}))

	want := "Always saves db-characters.zip. On macOS Safari, disable “Open safe files after downloading” to keep the archive."
	if !strings.Contains(body, want) {
		t.Errorf("library note missing %q: %s", want, body)
	}
}

func TestCharacterListMarksActiveRow(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{
		{ID: "id-1", Name: "Alice", Level: "3"},
		{ID: "id-2", Name: "Bob", Level: "5"},
	}, "id-2"))

	if got := strings.Count(body, `aria-current="true"`); got != 1 {
		t.Errorf("aria-current count = %d, want 1", got)
	}
	if !strings.Contains(body, `hx-target="#detail"`) {
		t.Error("character list missing htmx detail target")
	}

	for _, want := range []string{"Alice", "Level 3", "id-1"} {
		if !strings.Contains(linkContaining(t, body, "Alice"), want) {
			t.Errorf("Alice card link missing %q", want)
		}
	}
	for _, want := range []string{"Bob", "Level 5", "id-2"} {
		if !strings.Contains(linkContaining(t, body, "Bob"), want) {
			t.Errorf("Bob card link missing %q", want)
		}
	}
}

func TestClassSummary(t *testing.T) {
	tests := []struct {
		name    string
		classes []CharacterClass
		want    string
	}{
		{
			name:    "single",
			classes: []CharacterClass{{Name: "Barbarian", Level: "4"}},
			want:    "Barbarian 4",
		},
		{
			name: "multiclass preserves order",
			classes: []CharacterClass{
				{Name: "Barbarian", Level: "4"},
				{Name: "Wizard", Level: "3"},
			},
			want: "Barbarian 4 / Wizard 3",
		},
		{
			name:    "trims values",
			classes: []CharacterClass{{Name: "  Wizard ", Level: " 3\n"}},
			want:    "Wizard 3",
		},
		{
			name: "skips incomplete entries",
			classes: []CharacterClass{
				{Name: "Barbarian", Level: ""},
				{Name: "", Level: "2"},
				{Name: "Wizard", Level: "3"},
			},
			want: "Wizard 3",
		},
		{
			name:    "empty",
			classes: nil,
			want:    "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classSummary(tt.classes); got != tt.want {
				t.Errorf("classSummary() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCharacterListShowsClassSummary(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{{
		ID:    "id-1",
		Name:  "Alice",
		Level: "7",
		Classes: []CharacterClass{
			{Name: "Barbarian", Level: "4"},
			{Name: "Wizard", Level: "3"},
		},
	}}, ""))

	link := linkContaining(t, body, "Alice")
	if !strings.Contains(link, "Barbarian 4 / Wizard 3") {
		t.Errorf("class badge missing multiclass summary: %s", link)
	}
	if strings.Contains(link, "Level 7") {
		t.Errorf("class badge still shows the level fallback: %s", link)
	}
}

func TestCharacterListFallsBackToLevel(t *testing.T) {
	body := render(t, CharacterList([]CharacterItem{{
		ID:    "id-1",
		Name:  "Alice",
		Level: "3",
	}}, ""))

	if !strings.Contains(linkContaining(t, body, "Alice"), "Level 3") {
		t.Errorf("classless badge missing level fallback: %s", body)
	}
}

func TestCharacterDetailShowsClassSummary(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{
			ID:    "id-1",
			Name:  "Alice",
			Level: "7",
			Classes: []CharacterClass{
				{Name: "Barbarian", Level: "4"},
				{Name: "Wizard", Level: "3"},
			},
		},
	}))

	want := `<dt>Class</dt>\s*<dd>Barbarian 4 / Wizard 3</dd>`
	if !regexp.MustCompile(want).MatchString(body) {
		t.Errorf("detail missing %q: %s", want, body)
	}
}

func TestCharacterDetailFallsBackToLevel(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
	}))

	want := `<dt>Level</dt>\s*<dd>Level 3</dd>`
	if !regexp.MustCompile(want).MatchString(body) {
		t.Errorf("detail missing %q: %s", want, body)
	}
}

func TestCharacterAbilitiesOrder(t *testing.T) {
	got := CharacterAbilities(map[string]int{
		"charisma":     0,
		"strength":     3,
		"dexterity":    2,
		"constitution": 2,
		"intelligence": 0,
		"wisdom":       0,
	})
	want := []CharacterAbility{
		{Label: "STR", Bonus: 3},
		{Label: "DEX", Bonus: 2},
		{Label: "CON", Bonus: 2},
		{Label: "INT", Bonus: 0},
		{Label: "WIS", Bonus: 0},
		{Label: "CHA", Bonus: 0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CharacterAbilities() = %#v, want %#v", got, want)
	}
}

func TestCharacterDetailShowsAbilities(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
		Abilities: CharacterAbilities(map[string]int{
			"strength": 3,
			"charisma": -1,
		}),
	}))

	for _, want := range []string{
		`<h3 class="fgce-subheading">Abilities</h3>`,
		`<dt>STR</dt>`,
		`<dd>+3</dd>`,
		`<dt>CHA</dt>`,
		`<dd>-1</dd>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail fragment missing %q", want)
		}
	}
}

func TestCharacterDetailOmitsAbilitiesWhenMissing(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
	}))

	if strings.Contains(body, `class="fgce-abilities"`) {
		t.Error("detail fragment shows an empty abilities block")
	}
}

func TestCharacterDetailShowsSkills(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
		Skills: []CharacterSkill{
			{Name: "Perception", Total: 2, Prof: 1},
			{Name: "Arcana", Total: 7, Prof: 2},
			{Name: "Stealth", Total: 0, Prof: 0},
		},
	}))

	for _, want := range []string{
		`<h3 class="fgce-subheading">Skills</h3>`,
		`<span class="fgce-skill-total">+2</span>`,
		`<span class="fgce-skill-name">Perception</span>`,
		`<span class="fgce-skill-total">+7</span>`,
		`<span class="fgce-skill-name">Arcana</span>`,
		`<span class="fgce-skill-total">+0</span>`,
		`<span class="fgce-skill-name">Stealth</span>`,
		`<span class="fgce-sr-only">proficient</span>`,
		`<span class="fgce-sr-only">expertise</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail fragment missing %q", want)
		}
	}
	if strings.Count(body, "fgce-skill-marker") != 2 {
		t.Errorf("detail fragment markers = %d, want 2 (proficient and expertise)",
			strings.Count(body, "fgce-skill-marker"))
	}
}

func TestCharacterDetailOmitsSkillsWhenMissing(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
	}))

	if strings.Contains(body, `class="fgce-skills"`) {
		t.Error("detail fragment shows an empty skills block")
	}
	if strings.Contains(body, `<h3 class="fgce-subheading">Skills</h3>`) {
		t.Error("detail fragment shows a Skills heading with no skills")
	}
}

func TestLoaderShowsEmptyState(t *testing.T) {
	body := render(t, Loader(LoaderData{}))

	for _, want := range []string{
		"Load a Campaign",
		"No campaign loaded",
		`name="path"`,
		`action="/campaign"`,
		`href="/browse"`,
		">Load</button>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("loader fragment missing %q", want)
		}
	}
	if strings.Contains(body, `name="replace"`) {
		t.Error("empty loader offers a replace field")
	}
}

func TestLoaderReplacingWarnsAndPreselectsCurrentCampaign(t *testing.T) {
	body := render(t, Loader(LoaderData{
		Path:      `/campaigns/Curse of Strahd.xml`,
		Replacing: true,
		Warning:   "Loading another campaign replaces the current one.",
	}))

	for _, want := range []string{
		`value="/campaigns/Curse of Strahd.xml"`,
		`name="replace"`,
		`value="1"`,
		"Loading another campaign replaces the current one.",
		">Replace campaign</button>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("replace loader missing %q", want)
		}
	}
	if strings.Contains(body, "No campaign loaded") {
		t.Error("replace loader still claims no campaign is loaded")
	}
}

func TestLibraryOmitsCampaignChrome(t *testing.T) {
	body := render(t, Library(LibraryData{
		CampaignPath: "/campaigns/db.xml",
		Characters: []CharacterItem{
			{ID: "id-1", Name: "Alice", Level: "3"},
		},
	}))

	if strings.Contains(body, "/campaigns/db.xml") {
		t.Error("characters page still shows the campaign path")
	}
	if strings.Contains(body, `href="/load"`) {
		t.Error("characters page still shows the Load another… action")
	}
	if !strings.Contains(body, "1 character") {
		t.Error("characters page missing the list count")
	}
}

func TestCampaignPageShowsPathCountAndSwitchAction(t *testing.T) {
	body := render(t, Campaign(CampaignData{
		Path:  "/campaigns/Curse of Strahd.xml",
		Count: 3,
	}))

	for _, want := range []string{
		"Campaign",
		`<dt>Path</dt>`,
		`<code>/campaigns/Curse of Strahd.xml</code>`,
		`<dt>Characters</dt>`,
		"3 characters",
		`href="/load"`,
		"Load another…",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("campaign page missing %q", want)
		}
	}
}

func TestLayoutShowsCampaignAndCharactersNav(t *testing.T) {
	campaign := render(t, Layout(PageData{Title: "Campaign", ActiveNav: "campaign"}))
	if !strings.Contains(campaign, `href="/campaign"`) {
		t.Error("layout missing the Campaign nav link")
	}
	if !strings.Contains(campaign, `aria-current="page"`) {
		t.Error("layout missing the active nav marker")
	}

	characters := render(t, Layout(PageData{Title: "Characters", ActiveNav: "characters"}))
	if !strings.Contains(characters, `href="/"`) {
		t.Error("layout missing the Characters nav link")
	}
	if strings.Contains(characters, ">Library</a>") {
		t.Error("layout still shows the old Library nav label")
	}
}

func TestLayoutDeclaresFavicon(t *testing.T) {
	body := render(t, Layout(PageData{Title: "Characters", ActiveNav: "characters"}))

	if got := strings.Count(body, `rel="icon"`); got != 1 {
		t.Fatalf("icon links = %d, want exactly 1", got)
	}
	link := iconLink(t, body)
	for _, want := range []string{
		`rel="icon"`,
		`type="image/svg+xml"`,
		`href="/static/favicon.svg"`,
	} {
		if !strings.Contains(link, want) {
			t.Errorf("icon link %q missing %s", link, want)
		}
	}
	if strings.Contains(link, "http://") || strings.Contains(link, "https://") {
		t.Errorf("icon link %q points at an external host", link)
	}
}

// iconLink returns the single `<link ... rel="icon" ...>` element in body.
func iconLink(t *testing.T, body string) string {
	t.Helper()

	re := regexp.MustCompile(`<link[^>]*rel="icon"[^>]*>`)
	matches := re.FindAllString(body, -1)
	if len(matches) != 1 {
		t.Fatalf("found %d icon link elements, want 1: %q", len(matches), matches)
	}
	return matches[0]
}

func TestFormatNumber(t *testing.T) {
	tests := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1,000"},
		{6500, "6,500"},
		{355000, "355,000"},
		{-1000, "-1,000"},
	}
	for _, tt := range tests {
		if got := formatNumber(tt.in); got != tt.want {
			t.Errorf("formatNumber(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCharacterDetailShowsExperience(t *testing.T) {
	current, needed := 0, 6500
	body := render(t, CharacterDetail(CharacterDetailData{
		Character:         CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
		ExperienceCurrent: &current,
		ExperienceNeeded:  &needed,
	}))

	for _, want := range []string{
		`<dt>XP</dt>`,
		`<dd class="fgce-xp-value">0</dd>`,
		`<dt>XP NEEDED</dt>`,
		`<dd class="fgce-xp-value">6,500</dd>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail fragment missing %q", want)
		}
	}
}

func TestCharacterDetailOmitsExperienceWhenMissing(t *testing.T) {
	body := render(t, CharacterDetail(CharacterDetailData{
		Character: CharacterItem{ID: "id-1", Name: "Alice", Level: "3"},
	}))

	if strings.Contains(body, `<dt>XP</dt>`) || strings.Contains(body, `<dt>XP NEEDED</dt>`) {
		t.Error("detail fragment shows an empty experience block")
	}
}

// linkContaining returns the anchor element around the visible character name
// so tests can assert that the whole card is inside the link, not just the
// name. The row also carries a screen-reader label that mentions the name.
func linkContaining(t *testing.T, body, text string) string {
	t.Helper()

	marker := `<span class="fgce-character-name">` + text + `</span>`
	textIndex := strings.Index(body, marker)
	if textIndex < 0 {
		t.Fatalf("body does not contain visible character name %q", text)
	}
	start := strings.LastIndex(body[:textIndex], `<a class="fgce-character-link"`)
	if start < 0 {
		t.Fatalf("%q is not inside a character link", text)
	}
	end := strings.Index(body[start:], "</a>")
	if end < 0 {
		t.Fatalf("character link around %q is not closed", text)
	}
	return body[start : start+end+len("</a>")]
}
