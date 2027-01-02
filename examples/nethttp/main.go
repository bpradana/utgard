// Command nethttp puts decoys in front of a small application and then visits them as an attacker would.
// Everything runs on a local server at 127.0.0.1.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/bpradana/utgard"
)

const (
	settingsPath = "/api/admin/settings"
	servicesPath = "/api/admin/services"
	ordersPath   = "/orders"

	settingsID, servicesID = 1, 2

	realToken    = "real-token"
	secretLength = 32
)

func main() {
	err := run(context.Background(), os.Stdout)
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, output io.Writer) error {
	alerts := make(chan utgard.Event, 1)

	engine, err := newEngine(func(_ context.Context, event utgard.Event) {
		if event.Critical {
			alerts <- event
		}
	})
	if err != nil {
		return err
	}

	// The server listens on a free port at 127.0.0.1.
	server := httptest.NewServer(engine.Middleware(application()))
	defer server.Close()

	return visitor{client: server.Client(), address: server.URL, output: log.New(output, "", 0), alerts: alerts}.visit(ctx)
}

func newEngine(observer utgard.ObserverFunc) (*utgard.Engine, error) {
	// A real deployment loads the same secret on every replica and every start.
	secret := make([]byte, secretLength)
	_, _ = rand.Read(secret) // Documented to never return an error.

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		Decoys: []utgard.Decoy{
			{Path: settingsPath, Kind: "settings", ID: settingsID, Issues: true},
			{Path: servicesPath, Kind: "services", ID: servicesID, Requires: settingsID},
		},
		Observer: observer,
	})
	if err != nil {
		return nil, fmt.Errorf("create engine: %w", err)
	}

	return engine, nil
}

// application is the real service. It does its own authentication and knows nothing about decoys.
func application() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+ordersPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+realToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}
	})

	return mux
}
