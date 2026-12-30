package server

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// public is where idelia is in the browser for everyone. That page may use a
// server like the server's own.
const public = "https://idelia.cra.st"

// Page serves the web player's files from a folder.
func Page(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "frame-ancestors 'none'") // a page can't say this itself; it has the rest
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		p := path.Clean("/" + r.URL.Path)
		small := filepath.Join(dir, filepath.FromSlash(p)) + ".gz"
		if _, err := os.Stat(small); p != "/" && err == nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			if strings.HasSuffix(p, ".wasm") {
				h.Set("Content-Type", "application/wasm")
			}
			h.Set("Content-Encoding", "gzip")
			h.Set("Vary", "Accept-Encoding")
			http.ServeFile(w, r, small)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func noPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "This is an idelia server, without the web player. In idelia, open the settings with s and connect to this address.\n")
}

// allowed reports whether a request may come from where it does, and answers
// what browsers ask before they call another site. Every call needs a key all
// the same.
func allowed(w http.ResponseWriter, r *http.Request) (ok, done bool) {
	from := r.Header.Get("Origin")
	if from != public {
		return own(r), false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", public)
	h.Add("Vary", "Origin")
	if r.Method != http.MethodOptions {
		return true, false
	}
	h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Range")
	h.Set("Access-Control-Allow-Private-Network", "true")
	h.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
	return true, true
}

// own reports whether a request isn't sent by a browser for another site.
func own(r *http.Request) bool {
	from := r.Header.Get("Origin")
	if from == "" || r.Header.Get("Sec-Fetch-Site") == "same-origin" { // no page can set the latter
		return true
	}
	u, err := url.Parse(from)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}
