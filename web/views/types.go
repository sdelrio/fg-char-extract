// Package views contains the server-rendered templ components.
package views

import "fmt"

// PageData is the input for Layout. Phase 3 extends it with the loader and
// library states; Phase 2 only renders the server skeleton.
type PageData struct {
	Title          string
	Message        string
	CampaignPath   string
	CharacterCount int
}

// characterSummary renders a short, plural-aware count.
func characterSummary(n int) string {
	if n == 1 {
		return "1 character"
	}
	return fmt.Sprintf("%d characters", n)
}
