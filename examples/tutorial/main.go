// Command tutorial is the service of docs/getting-started.md: one public route, one protected route and two decoys.
package main

import (
	"context"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/bpradana/utgard"
)

func main() {
	secret, err := hex.DecodeString(os.Getenv("UTGARD_SECRET"))
	if err != nil {
		log.Fatal(err)
	}

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		Decoys: []utgard.Decoy{
			// Each setting shows a fake key…
			{Path: "/api/admin/settings", Kind: "settings", ID: 1, Issues: true},
			// …and the key opens this decoy.
			{Path: "/api/admin/services", Kind: "services", ID: 2, Requires: 1},
		},
		Observer: utgard.ObserverFunc(logSignal),
	})
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              "127.0.0.1:8081",
		Handler:           engine.Middleware(application()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Print("listening on http://", server.Addr)
	log.Fatal(server.ListenAndServe())
}

// logSignal prints what stands out. Ordinary decoy requests have no signal.
func logSignal(_ context.Context, event utgard.Event) {
	if event.Signal != "" {
		log.Printf("%s from %s, critical: %t", event.Signal, event.Client, event.Critical)
	}
}

// application is your real service. It knows nothing about decoys.
func application() http.Handler {
	routes := http.NewServeMux()

	routes.HandleFunc("GET /hello", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, "hello\n")
	})

	routes.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer my-real-token" {
			http.Error(w, "please sign in", http.StatusUnauthorized)

			return
		}

		answer(w, "your real orders\n")
	})

	return routes
}

func answer(w io.Writer, text string) {
	_, err := io.WriteString(w, text)
	if err != nil {
		log.Print(err)
	}
}
