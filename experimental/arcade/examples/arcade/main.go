// Command arcade mounts the puzzle beside a decoy. A small program then plays it over HTTP, wins a key and uses it.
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
	"github.com/bpradana/utgard/experimental/arcade"
)

const (
	gamePath    = "/api/internal/access"
	exportsPath = "/api/internal/exports"
	exportsID   = 1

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

	server := httptest.NewServer(engine.Middleware(http.NotFoundHandler())) // Your application.
	defer server.Close()

	player := player{client: server.Client(), address: server.URL, output: log.New(output, "", 0)}

	key, err := player.win(ctx)
	if err != nil {
		return err
	}

	err = player.use(ctx, key)
	if err != nil {
		return err
	}

	event := <-alerts
	player.output.Printf("CRITICAL %s: the key won in the puzzle was used on decoy %d", event.Signal, event.Decoy)

	return nil
}

func newEngine(observer utgard.ObserverFunc) (*utgard.Engine, error) {
	// A real deployment loads the same secret on every replica and every start.
	secret := make([]byte, secretLength)
	_, _ = rand.Read(secret) // Documented to never return an error.

	game, err := arcade.New(arcade.Config{Path: gamePath, Decoy: exportsID})
	if err != nil {
		return nil, fmt.Errorf("create arcade: %w", err)
	}

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		// The decoy requires its own key, and only the puzzle gives it away.
		Decoys:   []utgard.Decoy{{Path: exportsPath, Kind: "settings", ID: exportsID, Requires: exportsID}},
		Traps:    []utgard.Trap{game},
		Observer: observer,
	})
	if err != nil {
		return nil, fmt.Errorf("create engine: %w", err)
	}

	return engine, nil
}
