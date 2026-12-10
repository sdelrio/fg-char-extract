package views

import (
	"strings"

	"github.com/a-h/templ"
)

// ButtonVariant selects the shared button style. The zero value renders the
// secondary variant, matching the previous hand-written markup.
type ButtonVariant string

// Shared button variants.
const (
	ButtonPrimary   ButtonVariant = "primary"
	ButtonSecondary ButtonVariant = "secondary"
	ButtonGreen     ButtonVariant = "green"
)

// ButtonData is the input for Button. Type is omitted when empty; Class adds
// extra classes; Attrs carries htmx, data, and aria attributes that the typed
// props do not cover.
type ButtonData struct {
	Label    string
	Variant  ButtonVariant
	Type     string
	Class    string
	Disabled bool
	Attrs    templ.Attributes
}

// LinkButtonData is the input for LinkButton, a button-styled anchor.
type LinkButtonData struct {
	Label   string
	Variant ButtonVariant
	Href    string
	Attrs   templ.Attributes
}

// PanelData is the input for Panel and ArticlePanel. Title is optional; when it
// is set, TitleID names the heading the panel is labelled by.
type PanelData struct {
	Class   string
	Title   string
	TitleID string
	Attrs   templ.Attributes
}

// HelperData is the input for Helper, the repeated muted paragraph.
type HelperData struct {
	ID    string
	Class string
	Attrs templ.Attributes
}

// InputData is the input for Input, the shared text field.
type InputData struct {
	ID          string
	Name        string
	Type        string
	Value       string
	Placeholder string
	Class       string
	Attrs       templ.Attributes
}

// HiddenInputData is the input for HiddenInput.
type HiddenInputData struct {
	Name  string
	Value string
	Attrs templ.Attributes
}

// StatusItemData is one term/description row in a StatusList. Code wraps the
// value in <code>; ValueClass adds a class only when non-empty.
type StatusItemData struct {
	Label      string
	Value      string
	Code       bool
	ValueClass string
}

// DirectoryListData is the input for DirectoryList. A non-empty Target renders
// htmx links instead of plain navigation; AutofocusHref marks one row.
type DirectoryListData struct {
	ParentHref    string
	Dirs          []BrowseEntry
	Target        string
	AutofocusHref string
}

// DirectoryRowData is one directory link in a DirectoryList.
type DirectoryRowData struct {
	Href      string
	Label     string
	Target    string
	Autofocus bool
}

// NavLinkData is one main-navigation link.
type NavLinkData struct {
	Href   string
	Label  string
	Active bool
}

// buttonClass maps a variant to the shared class list, defaulting to secondary.
func buttonClass(variant ButtonVariant) string {
	switch variant {
	case ButtonPrimary:
		return "fgce-button fgce-button--primary"
	case ButtonGreen:
		return "fgce-button fgce-button--green"
	default:
		return "fgce-button fgce-button--secondary"
	}
}

// joinClasses joins the non-empty class names in order, so optional extras
// never leave a stray space.
func joinClasses(classes ...string) string {
	parts := make([]string, 0, len(classes))
	for _, class := range classes {
		if class != "" {
			parts = append(parts, class)
		}
	}
	return strings.Join(parts, " ")
}
