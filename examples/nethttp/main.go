// Command nethttp demonstrates local Utgard integration.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/bpradana/utgard"
)

func main() {
	h, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(os.Getenv("UTGARD_SECRET")))
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	srv := http.Server{Addr: "127.0.0.1:8080", Handler: h.Middleware(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
