// Command nethttp demonstrates local Utgard integration.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	utgard "github.com/bpradana/utgard/internal/legacy"
)

func main() {
	handler, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(os.Getenv("UTGARD_SECRET")))
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	srv := http.Server{Addr: "127.0.0.1:8080", Handler: handler.Middleware(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
