package character_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

func writeFixture(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "db.xml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}
	return path
}

func TestParseCapturesName(t *testing.T) {
	tests := []struct {
		name     string
		charXML  string
		wantName string
	}{
		{
			name:     "plain",
			charXML:  `<id-1><name>Alice</name><level>3</level></id-1>`,
			wantName: "Alice",
		},
		{
			name:     "entity value",
			charXML:  `<id-1><name>Bob &amp; Sue</name><level>3</level></id-1>`,
			wantName: "Bob & Sue",
		},
		{
			name:     "split char data",
			charXML:  `<id-1><name>Bob <![CDATA[&]]> Sue</name><level>3</level></id-1>`,
			wantName: "Bob & Sue",
		},
		{
			name:     "missing",
			charXML:  `<id-1><level>3</level></id-1>`,
			wantName: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>`+tt.charXML+`</charsheet></root>`)

			var got []*character.Character
			err := character.Parse(path, func(c *character.Character) error {
				got = append(got, c)
				return nil
			})
			if err != nil {
				t.Fatalf("Parse() failed: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("Parse() visited %d characters, want 1", len(got))
			}
			if got[0].Name != tt.wantName {
				t.Errorf("Name = %q, want %q", got[0].Name, tt.wantName)
			}
		})
	}
}

func TestParseVisitsEveryCharacter(t *testing.T) {
	path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name><level>3</level></id-1>
		<id-2><name>Bob</name><level>5</level></id-2>
	</charsheet></root>`)

	var got []*character.Character
	err := character.Parse(path, func(c *character.Character) error {
		got = append(got, c)
		return nil
	})
	if err != nil {
		t.Fatalf("Parse() failed: %v", err)
	}

	want := []struct {
		id    string
		name  string
		level string
	}{
		{id: "id-1", name: "Alice", level: "3"},
		{id: "id-2", name: "Bob", level: "5"},
	}
	if len(got) != len(want) {
		t.Fatalf("Parse() visited %d characters, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].ID != w.id || got[i].Name != w.name || got[i].Level != w.level {
			t.Errorf("character %d = {ID:%q Name:%q Level:%q}, want {ID:%q Name:%q Level:%q}",
				i, got[i].ID, got[i].Name, got[i].Level, w.id, w.name, w.level)
		}
	}
}

func TestParseCapturesClasses(t *testing.T) {
	tests := []struct {
		name    string
		charXML string
		want    []character.CharacterClass
	}{
		{
			name: "single class in document order",
			charXML: `<id-1><level>4</level><classes>
				<id-00001><level>4</level><name>Barbarian</name></id-00001>
			</classes></id-1>`,
			want: []character.CharacterClass{{Name: "Barbarian", Level: "4"}},
		},
		{
			name: "name before level",
			charXML: `<id-1><level>3</level><classes>
				<id-00001><name>Wizard</name><level>3</level></id-00001>
			</classes></id-1>`,
			want: []character.CharacterClass{{Name: "Wizard", Level: "3"}},
		},
		{
			name: "multiclass keeps document order",
			charXML: `<id-1><level>7</level><classes>
				<id-00001><level>4</level><name>Barbarian</name></id-00001>
				<id-00002><level>3</level><name>Wizard</name></id-00002>
			</classes></id-1>`,
			want: []character.CharacterClass{
				{Name: "Barbarian", Level: "4"},
				{Name: "Wizard", Level: "3"},
			},
		},
		{
			name: "entity-split class name",
			charXML: `<id-1><level>2</level><classes>
				<id-00001><level>2</level><name>Arcane <![CDATA[&]]> Divine</name></id-00001>
			</classes></id-1>`,
			want: []character.CharacterClass{{Name: "Arcane & Divine", Level: "2"}},
		},
		{
			name:    "no classes",
			charXML: `<id-1><name>Alice</name><level>4</level></id-1>`,
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>`+tt.charXML+`</charsheet></root>`)

			var got []*character.Character
			err := character.Parse(path, func(c *character.Character) error {
				got = append(got, c)
				return nil
			})
			if err != nil {
				t.Fatalf("Parse() failed: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("Parse() visited %d characters, want 1", len(got))
			}
			if !reflect.DeepEqual(got[0].Classes, tt.want) {
				t.Errorf("Classes = %#v, want %#v", got[0].Classes, tt.want)
			}
		})
	}
}

func TestParseCapturesSkills(t *testing.T) {
	tests := []struct {
		name    string
		charXML string
		want    []character.CharacterSkill
	}{
		{
			name: "skills keep document order and compute totals",
			charXML: `<id-1><profbonus type="number">2</profbonus><abilities>
				<strength><bonus type="number">3</bonus></strength>
				<wisdom><bonus type="number">0</bonus></wisdom>
			</abilities><skilllist>
				<public />
				<holder name="GM" owner="true" />
				<id-00001><name>Perception</name><prof type="number">1</prof><stat>wisdom</stat></id-00001>
				<id-00002><name>Athletics</name><prof type="number">2</prof><stat>strength</stat></id-00002>
				<id-00003><name>Stealth</name><prof type="number">0</prof><stat>dexterity</stat></id-00003>
			</skilllist></id-1>`,
			want: []character.CharacterSkill{
				{Name: "Perception", Stat: "wisdom", Prof: 1, Total: 2},
				{Name: "Athletics", Stat: "strength", Prof: 2, Total: 7},
				{Name: "Stealth", Stat: "dexterity", Prof: 0, Total: 0},
			},
		},
		{
			name: "totals wait for proficiency bonus and abilities after the list",
			charXML: `<id-1><skilllist>
				<id-00001><name>Perception</name><stat>wisdom</stat><prof type="number">1</prof></id-00001>
			</skilllist><abilities>
				<wisdom><bonus type="number">4</bonus></wisdom>
			</abilities><profbonus type="number">3</profbonus></id-1>`,
			want: []character.CharacterSkill{
				{Name: "Perception", Stat: "wisdom", Prof: 1, Total: 7},
			},
		},
		{
			name:    "no skill list",
			charXML: `<id-1><name>Alice</name><level>4</level></id-1>`,
			want:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>`+
				tt.charXML+`</charsheet></root>`)

			var got *character.Character
			err := character.Parse(path, func(c *character.Character) error {
				got = c
				return nil
			})
			if err != nil {
				t.Fatalf("Parse() failed: %v", err)
			}
			if got == nil {
				t.Fatal("Parse() visited no characters")
			}
			if !reflect.DeepEqual(got.Skills, tt.want) {
				t.Errorf("Skills = %#v, want %#v", got.Skills, tt.want)
			}
		})
	}
}

func TestParsePropagatesVisitError(t *testing.T) {
	var visited int
	path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>
		<id-1><name>Alice</name></id-1>
		<id-2><name>Bob</name></id-2>
	</charsheet></root>`)

	sentinel := errors.New("stop")
	err := character.Parse(path, func(c *character.Character) error {
		visited++
		if c.ID == "id-1" {
			return sentinel
		}
		return nil
	})

	if !errors.Is(err, sentinel) {
		t.Errorf("Parse() error = %v, want wrapped %v", err, sentinel)
	}
	if visited != 1 {
		t.Errorf("Parse() visited %d characters after error, want 1", visited)
	}
}

func TestParseNumericFields(t *testing.T) {
	tests := []struct {
		name       string
		charXML    string
		wantProf   int
		wantBonus  int
		bonusLabel string
	}{
		{
			name: "valid values",
			charXML: `<id-1><profbonus type="number">2</profbonus><abilities>
				<charisma><bonus type="number">3</bonus></charisma>
			</abilities></id-1>`,
			wantProf:   2,
			wantBonus:  3,
			bonusLabel: "charisma",
		},
		{
			name: "whitespace tolerated",
			charXML: `<id-1><profbonus type="number"> 2 </profbonus><abilities>
				<charisma><bonus type="number"> 3 </bonus></charisma>
			</abilities></id-1>`,
			wantProf:   2,
			wantBonus:  3,
			bonusLabel: "charisma",
		},
		{
			name: "malformed values fall back to zero",
			charXML: `<id-1><profbonus type="number">two</profbonus><abilities>
				<charisma><bonus type="number">three</bonus></charisma>
			</abilities></id-1>`,
			bonusLabel: "charisma",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>`+
				tt.charXML+`</charsheet></root>`)

			var got *character.Character
			err := character.Parse(path, func(c *character.Character) error {
				got = c
				return nil
			})
			if err != nil {
				t.Fatalf("Parse() failed: %v", err)
			}
			if got == nil {
				t.Fatal("Parse() visited no characters")
			}
			if got.ProfBonus != tt.wantProf {
				t.Errorf("ProfBonus = %d, want %d", got.ProfBonus, tt.wantProf)
			}
			if bonus := got.AbilityBonuses[tt.bonusLabel]; bonus != tt.wantBonus {
				t.Errorf("AbilityBonuses[%q] = %d, want %d", tt.bonusLabel, bonus, tt.wantBonus)
			}
		})
	}
}

func TestParseExperience(t *testing.T) {
	tests := []struct {
		name        string
		charXML     string
		wantCurrent *int
		wantNeeded  *int
	}{
		{
			name:        "valid values",
			charXML:     `<id-1><exp type="number">0</exp><expneeded type="number">6500</expneeded></id-1>`,
			wantCurrent: intPtr(0),
			wantNeeded:  intPtr(6500),
		},
		{
			name:        "whitespace tolerated",
			charXML:     `<id-1><exp type="number"> 1234 </exp><expneeded type="number"> 6500 </expneeded></id-1>`,
			wantCurrent: intPtr(1234),
			wantNeeded:  intPtr(6500),
		},
		{
			name:    "missing values",
			charXML: `<id-1></id-1>`,
		},
		{
			name:    "malformed values",
			charXML: `<id-1><exp type="number">lots</exp><expneeded type="number">lots</expneeded></id-1>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := writeFixture(t, `<?xml version="1.0"?><root><charsheet>`+
				tt.charXML+`</charsheet></root>`)

			var got *character.Character
			err := character.Parse(path, func(c *character.Character) error {
				got = c
				return nil
			})
			if err != nil {
				t.Fatalf("Parse() failed: %v", err)
			}
			if got == nil {
				t.Fatal("Parse() visited no characters")
			}
			assertIntPtr(t, "Experience.Current", got.Experience.Current, tt.wantCurrent)
			assertIntPtr(t, "Experience.Needed", got.Experience.Needed, tt.wantNeeded)
		})
	}
}

func intPtr(value int) *int {
	return &value
}

func assertIntPtr(t *testing.T, label string, got, want *int) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s = %d, want nil", label, *got)
		}
		return
	}
	if got == nil {
		t.Fatalf("%s = nil, want %d", label, *want)
	}
	if *got != *want {
		t.Errorf("%s = %d, want %d", label, *got, *want)
	}
}

func TestParseMissingFile(t *testing.T) {
	t.Parallel()

	err := character.Parse(filepath.Join(t.TempDir(), "missing.xml"), func(*character.Character) error {
		return nil
	})
	if err == nil {
		t.Fatal("Parse() succeeded for a missing file")
	}
	if !strings.Contains(err.Error(), "opening") {
		t.Errorf("Parse() error = %v, want an opening error", err)
	}
}

func ExampleFilename() {
	fmt.Println(character.Filename("db", &character.Character{ID: "id-00001", Level: "4"}))
	// Output: db_id-00001_4.xml
}
