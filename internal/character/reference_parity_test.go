package character_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

// twoCharacterReferences pairs each db-2-chars.xml character, in document
// order, with its raw Fantasy Grounds export and the allowlist that explains
// every node the extractor emits beyond that export (NFR-31, D-63).
var twoCharacterReferences = []struct {
	name      string
	reference string
	extra     map[string]string
}{
	{
		name:      "fistson",
		reference: "../../testdata/reference/db-2-chars-fistson-raw.xml",
		extra: map[string]string{
			"/locked[1]": "campaign DB keeps the sheet lock flag that the FG export omits",
		},
	},
	{
		name:      "healman",
		reference: "../../testdata/reference/db-2-chars-healman-raw.xml",
		extra: map[string]string{
			"/locked[1]": "campaign DB keeps the sheet lock flag that the FG export omits",
			"/powers[1]/id-00005[1]/actions[1]/id-00004[1]/atkmod[1]":                               "Shillelagh attack record keeps its stored attack modifier",
			"/powers[1]/id-00005[1]/actions[1]/id-00004[1]/atkprof[1]":                              "Shillelagh attack record keeps its stored attack proficiency flag",
			"/powers[1]/id-00005[1]/actions[1]/id-00005[1]/damagelist[1]/id-00001[1]/bonus[1]":      "stored damage bonus the FG export recomputes and omits",
			"/powers[1]/id-00005[1]/actions[1]/id-00005[1]/damagelist[1]/id-00001[1]/scalebonus[1]": "stored damage scale bonus the FG export recomputes and omits",
			"/powers[1]/id-00005[1]/actions[1]/id-00005[1]/damagelist[1]/id-00001[1]/statmult[1]":   "stored damage stat multiplier the FG export recomputes and omits",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]":                                         "second Shillelagh damage entry (d8 bludgeoning) stored in db-2-chars.xml",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/auto[1]":                                 "second Shillelagh damage entry: automation mode",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/autokey[1]":                              "second Shillelagh damage entry: automation key",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]":                           "second Shillelagh damage entry: damage list",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]":               "second Shillelagh damage entry: bludgeoning damage record",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]/bonus[1]":      "second Shillelagh damage entry: bonus",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]/dice[1]":       "second Shillelagh damage entry: d8",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]/scalebonus[1]": "second Shillelagh damage entry: scale bonus",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]/stat[1]":       "second Shillelagh damage entry: stat source",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]/statmult[1]":   "second Shillelagh damage entry: stat multiplier",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/damagelist[1]/id-00002[1]/type[1]":       "second Shillelagh damage entry: bludgeoning type",
			"/powers[1]/id-00005[1]/actions[1]/id-00006[1]/type[1]":                                 "second Shillelagh damage entry: action type",
		},
	},
}

// TestTwoCharacterReferenceParity proves the extractor preserves the content
// of the supplied Fantasy Grounds exports: every reference node, attribute, and
// text value appears in document order, and the only extraction-only nodes are
// the allowlisted ones that db-2-chars.xml stores and the FG export drops.
func TestTwoCharacterReferenceParity(t *testing.T) {
	characters := parseAllCharacters(t, "../../testdata/db-2-chars.xml")
	if len(characters) != len(twoCharacterReferences) {
		t.Fatalf("parse returned %d characters, want %d", len(characters), len(twoCharacterReferences))
	}

	for i, want := range twoCharacterReferences {
		t.Run(want.name, func(t *testing.T) {
			c := characters[i]
			for path, reason := range want.extra {
				if strings.TrimSpace(reason) == "" {
					t.Errorf("allowlist entry %s has no reason", path)
				}
			}

			var encoded bytes.Buffer
			if err := character.Encode(&encoded, c); err != nil {
				t.Fatalf("Encode(%s) failed: %v", c.ID, err)
			}
			got, dropped, err := normalizeCharacterXML(&encoded)
			if err != nil {
				t.Fatalf("normalizing the extraction: %v", err)
			}
			if dropped != len(c.Skills) {
				t.Errorf("normalization dropped %d injected skill totals, want %d (one per parsed skill)",
					dropped, len(c.Skills))
			}

			refFile, err := os.Open(want.reference)
			if err != nil {
				t.Fatalf("opening reference export: %v", err)
			}
			defer refFile.Close()

			reference, refDropped, err := normalizeCharacterXML(refFile)
			if err != nil {
				t.Fatalf("normalizing the reference export: %v", err)
			}
			if refDropped != 0 {
				t.Errorf("reference export contains %d skill totals, want none", refDropped)
			}

			diff := compareCharacterXML(reference, got)
			if len(diff.Missing) > 0 {
				t.Errorf("reference nodes missing from the extraction: %v", diff.Missing)
			}
			if len(diff.Changed) > 0 {
				t.Errorf("nodes with different attributes or text: %v", diff.Changed)
			}
			if len(diff.Order) > 0 {
				t.Errorf("shared nodes are out of document order: %v", diff.Order)
			}

			unexpected, stale := checkExtras(diff.Extra, want.extra)
			if len(unexpected) > 0 {
				t.Errorf("extraction-only nodes without an allowlist reason: %v", unexpected)
			}
			if len(stale) > 0 {
				t.Errorf("allowlist entries that no longer exist in the extraction: %v", stale)
			}
		})
	}
}

// TestReferenceParityDetectsDifferences proves the parity oracle is not
// vacuous: a dropped node, a changed value, a reordered pair, and an
// unexplained extra each surface as a failure.
func TestReferenceParityDetectsDifferences(t *testing.T) {
	reference := []xmlNode{
		newXMLNode("/name[1]", map[string]string{"type": "string"}, "Fistson"),
		newXMLNode("/level[1]", map[string]string{"type": "number"}, "4"),
		newXMLNode("/skilllist[1]/id-00001[1]/name[1]", map[string]string{}, "Perception"),
	}

	t.Run("missing reference node", func(t *testing.T) {
		diff := compareCharacterXML(reference, reference[1:])
		if len(diff.Missing) != 1 || diff.Missing[0] != "/name[1]" {
			t.Fatalf("Missing = %v, want [/name[1]]", diff.Missing)
		}
	})

	t.Run("changed text", func(t *testing.T) {
		extraction := cloneXMLNodes(reference)
		extraction[1].Text = "5"
		diff := compareCharacterXML(reference, extraction)
		if len(diff.Changed) != 1 || diff.Changed[0] != "/level[1]" {
			t.Fatalf("Changed = %v, want [/level[1]]", diff.Changed)
		}
	})

	t.Run("changed attribute", func(t *testing.T) {
		extraction := cloneXMLNodes(reference)
		extraction[0].Attrs["type"] = "number"
		diff := compareCharacterXML(reference, extraction)
		if len(diff.Changed) != 1 || diff.Changed[0] != "/name[1]" {
			t.Fatalf("Changed = %v, want [/name[1]]", diff.Changed)
		}
	})

	t.Run("reordered nodes", func(t *testing.T) {
		extraction := cloneXMLNodes(reference)
		extraction[0], extraction[1] = extraction[1], extraction[0]
		diff := compareCharacterXML(reference, extraction)
		if len(diff.Order) == 0 {
			t.Fatal("Order is empty, want an ordering divergence")
		}
	})

	t.Run("unexplained extra node", func(t *testing.T) {
		extraction := cloneXMLNodes(reference)
		extraction = append(extraction, newXMLNode("/locked[1]", map[string]string{"type": "number"}, "1"))
		diff := compareCharacterXML(reference, extraction)
		if len(diff.Extra) != 1 || diff.Extra[0] != "/locked[1]" {
			t.Fatalf("Extra = %v, want [/locked[1]]", diff.Extra)
		}
		unexpected, stale := checkExtras(diff.Extra, nil)
		if len(unexpected) != 1 || unexpected[0] != "/locked[1]" {
			t.Fatalf("unexpected = %v, want [/locked[1]]", unexpected)
		}
		if len(stale) != 0 {
			t.Fatalf("stale = %v, want none", stale)
		}
	})
}

// TestReferenceParityRejectsStaleAllowlist keeps the allowlist honest: an entry
// whose node no longer exists must fail instead of lingering as an excuse.
func TestReferenceParityRejectsStaleAllowlist(t *testing.T) {
	unexpected, stale := checkExtras(
		[]string{"/locked[1]"},
		map[string]string{
			"/locked[1]": "still present",
			"/gone[1]":   "refreshed fixture removed this node",
		},
	)
	if len(unexpected) != 0 {
		t.Fatalf("unexpected = %v, want none", unexpected)
	}
	if len(stale) != 1 || stale[0] != "/gone[1]" {
		t.Fatalf("stale = %v, want [/gone[1]]", stale)
	}
}
