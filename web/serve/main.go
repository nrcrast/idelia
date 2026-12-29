// Command serve shows the page for trying it out.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func main() {
	addr := flag.String("addr", "localhost:8484", "where to listen")
	dir := flag.String("dir", "web/dist", "the page's files")
	cert := flag.String("cert", "", "certificate, for https")
	key := flag.String("key", "", "its key")
	flag.Parse()
	h := handler(*dir)
	if *cert != "" {
		fmt.Printf("https://%s\n", *addr)
		log.Fatal(http.ListenAndServeTLS(*addr, *cert, *key, h))
	}
	fmt.Printf("http://%s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, h))
}

func handler(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "frame-ancestors 'none'") // a page can't say this itself; it has the rest
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		p := path.Clean("/" + r.URL.Path)
		small := filepath.Join(dir, filepath.FromSlash(p)) + ".gz"
		if _, err := os.Stat(small); err == nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			if strings.HasSuffix(p, ".wasm") {
				h.Set("Content-Type", "application/wasm")
			}
			h.Set("Content-Encoding", "gzip")
			http.ServeFile(w, r, small)
			return
		}
		files.ServeHTTP(w, r)
	})
}
