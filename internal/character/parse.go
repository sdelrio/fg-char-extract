// Package character is the domain layer: it parses Fantasy Grounds campaign
// databases, encodes standalone character documents, and owns the output
// filename rules.
package character

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Character is one entry of a campaign's <charsheet> or <charsheets> section.
// Tokens holds the filtered XML of the entry, in document order.
type Character struct {
	ID             string
	Name           string
	Level          string
	Classes        []CharacterClass
	Skills         []CharacterSkill
	Tokens         []xml.Token
	ProfBonus      int
	AbilityBonuses map[string]int
	Experience     Experience
}

// Experience is the character's current XP and the XP needed for the next
// level. A nil field means the element was absent or not numeric.
type Experience struct {
	Current *int
	Needed  *int
}

// CharacterClass is one entry of a character's <classes> block. Classes keep
// document order; Level is the level in that class, not the total level.
type CharacterClass struct {
	Name  string
	Level string
}

// CharacterSkill is one entry of a character's <skilllist> block. Skills keep
// document order; Total is filled once the proficiency bonus and ability
// bonuses are known.
type CharacterSkill struct {
	Name  string
	Stat  string
	Prof  int
	Total int
}

// skillTotal is the one formula shared by Encode and the preview, so the
// exported XML and the UI cannot drift.
func skillTotal(abilityBonus, prof, profBonus int) int {
	return abilityBonus + prof*profBonus
}

// computeSkillTotals fills Total for every parsed skill. It runs when the
// character end tag is seen, because <profbonus> and <abilities> may appear
// after <skilllist>.
func (c *Character) computeSkillTotals() {
	for i := range c.Skills {
		skill := &c.Skills[i]
		skill.Total = skillTotal(c.AbilityBonuses[skill.Stat], skill.Prof, c.ProfBonus)
	}
}

// ignored reports whether a tag is a Fantasy Grounds metadata wrapper rather
// than character content. Equivalent to `^(public|holder.*)$` without
// compiling a regular expression.
func ignored(name string) bool {
	return name == "public" || strings.HasPrefix(name, "holder")
}

// parseInt parses a Fantasy Grounds numeric value, tolerating surrounding
// whitespace. It reports false instead of returning a partial value.
func parseInt(raw string) (int, bool) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	return value, err == nil
}

// documentInfo records the structural facts LoadCampaign validates: the
// document element name, whether a character section was seen, and how many
// characters were visited. Parse discards it; the campaign loader owns the
// identity policy.
type documentInfo struct {
	root       string
	hasSection bool
	characters int
}

// Parse streams characters from filename and calls visit once per character.
// It stays permissive: only LoadCampaign decides whether the document is a
// campaign database.
func Parse(filename string, visit func(*Character) error) error {
	_, err := parseDocument(filename, visit)
	return err
}

// parseDocument is the shared token loop. It reports the document structure
// alongside the streaming behavior of Parse.
func parseDocument(filename string, visit func(*Character) error) (documentInfo, error) {
	var info documentInfo

	// The campaign path is user input; opening it is the feature.
	f, err := os.Open(filename) // #nosec G304 -- user-supplied campaign path
	if err != nil {
		return info, fmt.Errorf("opening %s: %w", filename, err)
	}
	defer f.Close()

	decoder := xml.NewDecoder(f)

	var (
		inCharsheet bool
		currentChar *Character
		xmlDepth    int
		p1, p2, p3  string
	)

	for {
		t, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return info, fmt.Errorf("decoding token: %w", err)
		}

		// Ensure we work with a copy to avoid internal buffer reuse issues.
		tok := xml.CopyToken(t)

		switch token := tok.(type) {
		case xml.StartElement:
			if info.root == "" {
				info.root = token.Name.Local
			}

			if !inCharsheet && (token.Name.Local == "charsheet" || token.Name.Local == "charsheets") {
				inCharsheet = true
				info.hasSection = true
				continue
			}

			if inCharsheet {
				if currentChar == nil {
					if ignored(token.Name.Local) {
						if err := skipElement(decoder, token); err != nil {
							return info, err
						}
						continue
					}
					currentChar = &Character{
						ID:             token.Name.Local,
						Tokens:         []xml.Token{tok},
						AbilityBonuses: make(map[string]int),
					}
					xmlDepth = 1
				} else {
					if ignored(token.Name.Local) {
						if err := skipElement(decoder, token); err != nil {
							return info, err
						}
						continue
					}

					xmlDepth++
					currentChar.Tokens = append(currentChar.Tokens, tok)
					switch xmlDepth {
					case 2:
						p1 = token.Name.Local
					case 3:
						p2 = token.Name.Local
						if p1 == "classes" {
							currentChar.Classes = append(currentChar.Classes, CharacterClass{})
						}
						if p1 == "skilllist" {
							currentChar.Skills = append(currentChar.Skills, CharacterSkill{})
						}
					case 4:
						p3 = token.Name.Local
					}
				}
			}

		case xml.EndElement:
			if inCharsheet {
				if currentChar != nil {
					currentChar.Tokens = append(currentChar.Tokens, tok)
					if xmlDepth == 1 && token.Name.Local == currentChar.ID {
						// End of character.
						currentChar.computeSkillTotals()
						info.characters++
						if err := visit(currentChar); err != nil {
							return info, fmt.Errorf("visiting character %s: %w", currentChar.ID, err)
						}
						currentChar = nil
						xmlDepth = 0
					} else {
						xmlDepth--
					}
				} else if token.Name.Local == "charsheet" || token.Name.Local == "charsheets" {
					inCharsheet = false
				}
			}

		case xml.CharData:
			if inCharsheet && currentChar != nil {
				currentChar.Tokens = append(currentChar.Tokens, tok)
				cdStr := string(token)
				if xmlDepth == 2 {
					switch p1 {
					case "level":
						currentChar.Level = cdStr
					case "profbonus":
						if value, ok := parseInt(cdStr); ok {
							currentChar.ProfBonus = value
						}
					case "exp":
						if value, ok := parseInt(cdStr); ok {
							currentChar.Experience.Current = &value
						}
					case "expneeded":
						if value, ok := parseInt(cdStr); ok {
							currentChar.Experience.Needed = &value
						}
					case "name":
						// Append every chunk so split character data is not truncated.
						currentChar.Name += cdStr
					}
				} else if xmlDepth == 4 {
					if p1 == "abilities" && p3 == "bonus" {
						if bonus, ok := parseInt(cdStr); ok {
							currentChar.AbilityBonuses[p2] = bonus
						}
					}
					if p1 == "classes" && len(currentChar.Classes) > 0 {
						class := &currentChar.Classes[len(currentChar.Classes)-1]
						switch p3 {
						case "name":
							// Append every chunk so split values are not truncated.
							class.Name += cdStr
						case "level":
							class.Level += cdStr
						}
					}
					if p1 == "skilllist" && len(currentChar.Skills) > 0 {
						skill := &currentChar.Skills[len(currentChar.Skills)-1]
						switch p3 {
						case "name":
							// Append every chunk so split values are not truncated.
							skill.Name += cdStr
						case "stat":
							skill.Stat += strings.TrimSpace(cdStr)
						case "prof":
							if value, ok := parseInt(cdStr); ok {
								skill.Prof = value
							}
						}
					}
				}
			}

		default:
			if inCharsheet && currentChar != nil {
				currentChar.Tokens = append(currentChar.Tokens, tok)
			}
		}
	}

	return info, nil
}

// skipElement consumes the rest of a nested element and its subtree.
func skipElement(d *xml.Decoder, start xml.StartElement) error {
	depth := 1
	for {
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				return nil
			}
		}
	}
}
