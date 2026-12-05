// Command spruce-web runs the web service locally:
//
//	GITHUB_TOKEN=$(gh auth token) go run ./cmd/spruce-web
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/Emil-02/gh-spruce/web"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "listen address")
	static := flag.String("public", "public", "directory with static files")
	flag.Parse()

	mux := http.NewServeMux()
	mux.Handle("/api/", web.Default())
	mux.Handle("/u/", web.Default())
	mux.Handle("/", http.FileServer(http.Dir(*static)))
	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Must outlast the 25s GitHub audit timeout in web.Config.
		WriteTimeout:   40 * time.Second,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	log.Printf("gh-spruce web on http://%s", *addr)
	log.Fatal(srv.ListenAndServe())
}
