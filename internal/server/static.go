package server

import (
	"io/fs"
	"net/http"
)

// staticHandler serves embedded assets with the cache policy from SPEC §4.6:
// one day of public caching in release builds and no-cache in dev.
func staticHandler(fsys fs.FS, dev bool) http.Handler {
	files := http.FileServer(http.FS(fsys))
	cacheControl := "public, max-age=86400"
	if dev {
		cacheControl = "no-cache"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControl)
		http.StripPrefix("/static/", files).ServeHTTP(w, r)
	})
}
