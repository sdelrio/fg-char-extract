package views

import (
	"strings"
	"testing"
)

func TestLayoutAddsHTMXConfigWithoutInlineStyles(t *testing.T) {
	body := render(t, Layout(PageData{
		Title:     "Library",
		Eyebrow:   "Extract",
		ActiveNav: "library",
		Content:   Loader(LoaderData{}),
	}))

	if !strings.Contains(body, `name="htmx-config"`) {
		t.Error("layout missing htmx config meta")
	}
	if !strings.Contains(body, "includeIndicatorCSS") {
		t.Error("layout htmx config missing includeIndicatorCSS")
	}
	if strings.Contains(body, "style=") || strings.Contains(body, "<style") {
		t.Error("layout contains inline styles")
	}
	for _, want := range []string{
		`href="/static/css/tokens.css"`,
		`href="/static/css/app.css"`,
		`href="/static/css/prism.css"`,
		`src="/static/js/prism-core.min.js"`,
		`src="/static/js/prism-markup.min.js"`,
		`src="/static/js/htmx.min.js"`,
		`src="/static/js/app.js"`,
		`data-manual`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("layout missing %q", want)
		}
	}
	for _, unwanted := range []string{
		"character-filter.js",
		"character-sort.js",
		"character-filename.js",
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("layout still loads per-helper script %q", unwanted)
		}
	}
}

func TestLayoutShowsVersion(t *testing.T) {
	body := render(t, Layout(PageData{
		Title:   "Library",
		Version: "v9.9.9",
	}))

	headerEnd := strings.Index(body, "</header>")
	if headerEnd < 0 || !strings.Contains(body[:headerEnd], "fgce-version") {
		t.Error("layout missing top-right version in the header")
	}
	if !strings.Contains(body, "Version v9.9.9") {
		t.Errorf("layout missing version label: %s", body)
	}
	if strings.Contains(body, "fgce-footer-version") {
		t.Error("layout still renders the version in the footer")
	}
}

func TestLoaderEscapesUserData(t *testing.T) {
	body := render(t, Loader(LoaderData{
		Path:  `/tmp/<campaign>&"`,
		Error: `Could not load <script>alert(1)</script>`,
	}))

	for _, want := range []string{
		`/tmp/&lt;campaign&gt;&amp;&#34;`,
		`Could not load &lt;script&gt;alert(1)&lt;/script&gt;`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("loader missing escaped %q", want)
		}
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("loader rendered user data as live markup")
	}
}

func TestBrowseEscapesUserData(t *testing.T) {
	body := render(t, Browse(BrowseData{
		Path: `/tmp/<campaign>`,
		Dirs: []BrowseEntry{{
			Name: `a&b`,
			Path: `/tmp/a&b`,
			Href: `/browse?path=%2Ftmp%2Fa%26b`,
		}},
		Files: []BrowseEntry{{
			Name: `db<1>.xml`,
			Path: `/tmp/db<1>.xml`,
			Href: `/browse?path=%2Ftmp%2Fdb%3C1%3E.xml`,
		}},
	}))

	for _, want := range []string{
		`/tmp/&lt;campaign&gt;`,
		`a&amp;b/`,
		`db&lt;1&gt;.xml`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("browse missing escaped %q", want)
		}
	}
	if strings.Contains(body, "<campaign>") || strings.Contains(body, "db<1>") {
		t.Error("browse rendered user data as live markup")
	}
}
