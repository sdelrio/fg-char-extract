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
		`src="/static/js/htmx.min.js"`,
		`src="/static/js/app.js"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("layout missing %q", want)
		}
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
