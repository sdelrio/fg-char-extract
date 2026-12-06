// Package web embeds the static assets of the local UI: the design tokens,
// styles, app script, vendored htmx and Prism, and the logo.
//
// The tree stays at the module root and is embedded here because go:embed
// patterns are package-relative and cannot reach a parent directory.
package web

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed static
var embedded embed.FS

var staticFS = mustSub(embedded, "static")

// Static returns the embedded web/static tree with the "static" prefix
// removed, so a path such as "css/app.css" resolves to web/static/css/app.css.
func Static() fs.FS {
	return staticFS
}

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		// dir names a directory that is embedded above, so this cannot fail.
		panic(fmt.Sprintf("embedding %s: %v", dir, err))
	}
	return sub
}
