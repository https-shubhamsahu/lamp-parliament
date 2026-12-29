// Package web holds the screens. They work without internet: fonts, drawings
// and scripts are all inside the program.
package web

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed *.html *.css *.js fonts/*.woff2
var files embed.FS

func Handler() http.Handler {
	static := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/switch", "/lamp":
			r.URL.Path += ".html"
		}
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasPrefix(r.URL.Path, "/fonts/") {
			w.Header().Set("Cache-Control", "max-age=604800")
		}
		static.ServeHTTP(w, r)
	})
}
