package views

import (
	"bytes"
	"context"
	"io"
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
		"Proficiency bonus",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail fragment missing %q", want)
		}
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("detail fragment renders XML as live markup")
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
	if !strings.Contains(body, "Alice") || !strings.Contains(body, "Bob") {
		t.Error("character list missing names")
	}
	if !strings.Contains(body, `hx-target="#detail"`) {
		t.Error("character list missing htmx detail target")
	}
}
