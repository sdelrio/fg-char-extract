package extract

import (
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

func TestAssignUniqueNames(t *testing.T) {
	targets := []Target{
		{Character: &character.Character{ID: "a"}, Dir: "/out", Name: "hero.xml"},
		{Character: &character.Character{ID: "b"}, Dir: "/out", Name: "Hero.XML"},
		{Character: &character.Character{ID: "c"}, Dir: "/out", Name: "hero.xml"},
		{Character: &character.Character{ID: "d"}, Dir: "/other", Name: "hero.xml"},
		{Character: &character.Character{ID: "e"}, Dir: "/out", Name: "hero_1.xml"},
	}
	want := []string{"hero.xml", "Hero_1.XML", "hero_2.xml", "hero.xml", "hero_1_1.xml"}

	assignUniqueNames(targets)

	for i := range targets {
		if targets[i].Name != want[i] {
			t.Errorf("target %d name = %q, want %q", i, targets[i].Name, want[i])
		}
	}
}
