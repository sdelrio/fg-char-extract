package views

import (
	"strings"
	"testing"
)

func TestOutputDialogRendersDirectoryPicker(t *testing.T) {
	body := render(t, OutputDialog(OutputDialogData{
		Dir:           "/tmp/work",
		ParentHref:    "/output-dialog?dir=%2Ftmp",
		AutofocusHref: "/output-dialog?dir=%2Ftmp",
		Dirs: []BrowseEntry{
			{
				Name: "a&b",
				Path: "/tmp/work/a&b",
				Href: "/output-dialog?dir=%2Ftmp%2Fwork%2Fa%26b",
			},
		},
	}))

	for _, want := range []string{
		`data-output-dialog-content`,
		`data-dir="/tmp/work"`,
		`id="output-dialog-title"`,
		"Choose output directory",
		"Current directory:",
		`hx-target="#output-dialog"`,
		"Parent directory",
		`data-autofocus`,
		"a&amp;b/",
		`data-output-confirm`,
		"Use this directory",
		`data-output-cancel`,
		">Cancel</button>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("output dialog missing %q: %s", want, body)
		}
	}
	for _, unwanted := range []string{
		"a&b/",
		`name="filename"`,
		"Save ",
		"<html",
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("output dialog contains %q: %s", unwanted, body)
		}
	}
}

func TestOutputDialogErrorKeepsNavigationUsable(t *testing.T) {
	body := render(t, OutputDialog(OutputDialogData{
		Dir:        "/tmp/work",
		ParentHref: "/output-dialog?dir=%2Ftmp",
		Error:      "Could not open that directory. Choose an existing folder.",
	}))

	for _, want := range []string{
		"Could not open that directory",
		"Parent directory",
		`hx-target="#output-dialog"`,
		`data-output-confirm`,
		"Use this directory",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error dialog missing %q: %s", want, body)
		}
	}
}
