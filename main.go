package main

import (
	"log"
	"net/http"
	"os"
)

// Set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	addr := ":" + envOr("PORT", "8080")
	log.Printf("pingbuddy %s listening on %s", version, addr)
	log.Fatal(http.ListenAndServe(addr, newServer()))
}

func newServer() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	return mux
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
