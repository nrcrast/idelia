// Command serve shows the page for trying it out.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/nrcrast/idelia/internal/server"
)

func main() {
	addr := flag.String("addr", "localhost:8484", "where to listen")
	dir := flag.String("dir", "web/dist", "the page's files")
	cert := flag.String("cert", "", "certificate, for https")
	key := flag.String("key", "", "its key")
	flag.Parse()
	h := server.Page(*dir)
	if *cert != "" {
		fmt.Printf("https://%s\n", *addr)
		log.Fatal(http.ListenAndServeTLS(*addr, *cert, *key, h))
	}
	fmt.Printf("http://%s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, h))
}
