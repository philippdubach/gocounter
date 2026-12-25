package app

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
)

// static serves the files in web. It is made once, because the tests start a
// server each, and compressing the files took longer than the rest of its start.
var static = sync.OnceValue(func() http.Handler {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	return staticHandler(web)
})

// staticHandler serves the built dashboard and the tracking script. Scripts and
// styles are compressed once, at the start.
func staticHandler(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	zipped := map[string][]byte{}
	err := fs.WalkDir(web, ".", func(name string, d fs.DirEntry, err error) error {
		if ext := path.Ext(name); err != nil || ext != ".js" && ext != ".css" {
			return err
		}
		b, err := fs.ReadFile(web, name)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		w.Write(b) // Writes to a buffer cannot fail.
		w.Close()
		zipped["/"+name] = buf.Bytes()
		return nil
	})
	if err != nil {
		panic(err) // The files are part of the program.
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		switch {
		case strings.HasPrefix(r.URL.Path, "/assets/"): // File names contain a hash.
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		case r.URL.Path == "/script.js":
			h.Set("Cache-Control", "public, max-age=86400")
			h.Set("Cross-Origin-Resource-Policy", "cross-origin")
		default:
			h.Set("Cache-Control", "no-cache")
		}
		b, ok := zipped[r.URL.Path]
		if ok {
			h.Set("Vary", "Accept-Encoding")
		}
		if !ok || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			files.ServeHTTP(w, r)
			return
		}
		h.Set("Content-Type", mime.TypeByExtension(path.Ext(r.URL.Path)))
		h.Set("Content-Encoding", "gzip")
		w.Write(b)
	})
}
