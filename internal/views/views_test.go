package views

import (
	"bytes"
	"context"
	"io"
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
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail fragment missing %q", want)
		}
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
