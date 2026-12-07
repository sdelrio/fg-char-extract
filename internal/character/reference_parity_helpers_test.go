package character_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"sort"
	"strings"
	"testing"

	"github.com/sdelrio/fg-char-extract/internal/character"
)

// xmlNode is one flattened element of a character: its occurrence-indexed
// path, its attributes, and its text after newline normalization.
type xmlNode struct {
	Path  string
	Attrs map[string]string
	Text  string
}

// parityDiff lists the ways an extraction disagrees with a reference export.
type parityDiff struct {
	Missing []string // reference paths absent from the extraction
	Changed []string // shared paths whose attributes or text differ
	Extra   []string // extraction paths absent from the reference
	Order   []string // first relative-order divergence between shared paths
}

func newXMLNode(path string, attrs map[string]string, text string) xmlNode {
	if attrs == nil {
		attrs = map[string]string{}
	}
	return xmlNode{Path: path, Attrs: attrs, Text: text}
}

// cloneXMLNodes deep-copies nodes so a test can mutate one side safely.
func cloneXMLNodes(nodes []xmlNode) []xmlNode {
	out := make([]xmlNode, len(nodes))
	for i, node := range nodes {
		attrs := make(map[string]string, len(node.Attrs))
		for key, value := range node.Attrs {
			attrs[key] = value
		}
		out[i] = xmlNode{Path: node.Path, Attrs: attrs, Text: node.Text}
	}
	return out
}

// parseAllCharacters collects a campaign file's characters in document order.
func parseAllCharacters(t *testing.T, path string) []*character.Character {
	t.Helper()

	var characters []*character.Character
	if err := character.Parse(path, func(c *character.Character) error {
		characters = append(characters, c)
		return nil
	}); err != nil {
		t.Fatalf("Parse(%q) failed: %v", path, err)
	}
	return characters
}

// xmlFrame tracks one open element while normalizing.
type xmlFrame struct {
	tag       string
	path      string
	counts    map[string]int
	nodeIndex int
	skipped   bool
	text      bytes.Buffer
}

// normalizeCharacterXML flattens the <character> element of a document into
// ordered nodes, applying the parity rules from SPEC NFR-31: whitespace-only
// text and indentation are ignored, filtered public/holder* elements and the
// encoder-injected skill totals are dropped, and CR/CRLF collapse to LF.
// It returns the number of dropped skill totals so callers can prove the
// normalization hid only that known addition.
func normalizeCharacterXML(r io.Reader) ([]xmlNode, int, error) {
	dec := xml.NewDecoder(r)

	var (
		stack  []*xmlFrame
		nodes  []xmlNode
		totals int
	)

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, err
		}

		switch token := tok.(type) {
		case xml.StartElement:
			f := &xmlFrame{tag: token.Name.Local, nodeIndex: -1, counts: map[string]int{}}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				switch {
				case parent.skipped:
					f.skipped = true
				case isFilteredTag(f.tag):
					f.skipped = true
				case isInjectedSkillTotal(f.tag, stack):
					f.skipped = true
					totals++
				}
				if !f.skipped {
					parent.counts[f.tag]++
					switch {
					case parent.tag == "character":
						f.path = fmt.Sprintf("/%s[%d]", f.tag, parent.counts[f.tag])
					case parent.path != "":
						f.path = fmt.Sprintf("%s/%s[%d]", parent.path, f.tag, parent.counts[f.tag])
					}
					if f.path != "" {
						attrs := make(map[string]string, len(token.Attr))
						for _, attr := range token.Attr {
							attrs[attr.Name.Local] = attr.Value
						}
						nodes = append(nodes, xmlNode{Path: f.path, Attrs: attrs})
						f.nodeIndex = len(nodes) - 1
					}
				}
			}
			stack = append(stack, f)
		case xml.CharData:
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				if !top.skipped {
					top.text.Write(token)
				}
			}
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.nodeIndex >= 0 {
				if text := normalizeXMLText(f.text.String()); text != "" {
					nodes[f.nodeIndex].Text = text
				}
			}
		}
	}

	return nodes, totals, nil
}

// isFilteredTag mirrors the extractor's skip rule for campaign-only elements.
func isFilteredTag(tag string) bool {
	return tag == "public" || strings.HasPrefix(tag, "holder")
}

// isInjectedSkillTotal reports whether the element is the encoder-added
// <total> child of a <skilllist>/<id-*> entry. Totals anywhere else stay
// comparable.
func isInjectedSkillTotal(tag string, stack []*xmlFrame) bool {
	if tag != "total" || len(stack) < 2 {
		return false
	}
	parent := stack[len(stack)-1]
	return strings.HasPrefix(parent.tag, "id-") && stack[len(stack)-2].tag == "skilllist"
}

// normalizeXMLText collapses CRLF and lone CR to LF and trims surrounding
// indentation; whitespace-only text becomes empty and is ignored by callers.
func normalizeXMLText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimSpace(text)
}

// compareCharacterXML reports how the extraction differs from the reference.
// Shared nodes must keep reference order, attributes, and text.
func compareCharacterXML(reference, extraction []xmlNode) parityDiff {
	refByPath := indexXMLNodes(reference)
	outByPath := indexXMLNodes(extraction)

	var diff parityDiff
	for _, node := range reference {
		got, ok := outByPath[node.Path]
		switch {
		case !ok:
			diff.Missing = append(diff.Missing, node.Path)
		case !maps.Equal(node.Attrs, got.Attrs) || node.Text != got.Text:
			diff.Changed = append(diff.Changed, node.Path)
		}
	}
	for _, node := range extraction {
		if _, ok := refByPath[node.Path]; !ok {
			diff.Extra = append(diff.Extra, node.Path)
		}
	}

	var refOrder, outOrder []string
	for _, node := range reference {
		if _, ok := outByPath[node.Path]; ok {
			refOrder = append(refOrder, node.Path)
		}
	}
	for _, node := range extraction {
		if _, ok := refByPath[node.Path]; ok {
			outOrder = append(outOrder, node.Path)
		}
	}
	for i := range refOrder {
		if refOrder[i] != outOrder[i] {
			diff.Order = append(diff.Order,
				fmt.Sprintf("index %d: reference %q, extraction %q", i, refOrder[i], outOrder[i]))
			break
		}
	}

	return diff
}

func indexXMLNodes(nodes []xmlNode) map[string]xmlNode {
	index := make(map[string]xmlNode, len(nodes))
	for _, node := range nodes {
		index[node.Path] = node
	}
	return index
}

// checkExtras splits the extraction-only paths into unexplained ones and
// allowlist entries that no longer describe anything, so the allowlist cannot
// rot into a blanket exemption.
func checkExtras(extra []string, allowlist map[string]string) (unexpected, stale []string) {
	present := make(map[string]bool, len(extra))
	for _, path := range extra {
		present[path] = true
		if _, ok := allowlist[path]; !ok {
			unexpected = append(unexpected, path)
		}
	}
	for path := range allowlist {
		if !present[path] {
			stale = append(stale, path)
		}
	}
	sort.Strings(unexpected)
	sort.Strings(stale)
	return unexpected, stale
}
