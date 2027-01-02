// Package arcade is an optional trap for Utgard. It offers a block puzzle as the way to get an access key. Playing
// costs a visitor time, and the key is a decoy key, so using it raises a critical alert.
//
// This module is experimental and stays at v0. Mount it only on a path that no real user has a reason to visit.
package arcade

import (
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/bpradana/utgard"
)

// Mode decides whether the puzzle has an end.
type Mode string

const (
	// Long gives the key after 40 lines. It is the default, because a used key is the strongest signal.
	Long Mode = "long"
	// Endless asks for 40 more lines each time and never gives a key.
	Endless Mode = "endless"
)

var (
	errDecoy = errors.New("decoy must be the ID of a decoy")
	errMode  = errors.New("unknown mode")
)

// Config configures an Arcade. Path and Decoy are required.
type Config struct {
	// Path is an unused literal path such as "/api/internal/access". The arcade owns it, Path+"/sessions" and
	// Path+"/moves".
	Path string
	// Decoy is the ID of the decoy whose key a winner gets. Use a decoy that requires its own key, so that the key is
	// worth something. With an unknown ID, the arcade answers 404.
	Decoy uint16
	// Mode is Long or Endless. Default Long.
	Mode Mode
}

// Stats counts activity since New.
type Stats struct {
	Sessions, Moves, Wins uint64
}

// Arcade is a utgard.Trap. It keeps no game, only the request rate of recent clients.
type Arcade struct {
	path    string
	decoy   uint16
	endless bool
	limits  *limiter

	sessions, moves, wins atomic.Uint64
}

// New validates cfg. Add the result to utgard.Config.Traps.
func New(cfg Config) (*Arcade, error) {
	if cfg.Decoy == 0 {
		return nil, errDecoy
	}

	switch cfg.Mode {
	case "", Long, Endless:
	default:
		return nil, fmt.Errorf("%q: %w", cfg.Mode, errMode)
	}

	return &Arcade{path: cfg.Path, decoy: cfg.Decoy, endless: cfg.Mode == Endless, limits: newLimiter()}, nil
}

// Paths returns the three owned paths.
func (a *Arcade) Paths() []string {
	return []string{a.path, a.path + "/sessions", a.path + "/moves"}
}

// Stats returns counters since New.
func (a *Arcade) Stats() Stats {
	return Stats{Sessions: a.sessions.Load(), Moves: a.moves.Load(), Wins: a.wins.Load()}
}

// Serve answers one request.
func (a *Arcade) Serve(w http.ResponseWriter, r *http.Request, trap utgard.TrapContext) {
	if !a.limits.allow(trap.Client) {
		w.Header().Set("Retry-After", "1")
		trap.Refuse(http.StatusTooManyRequests)

		return
	}

	_, known := trap.DecoyKey(a.decoy)
	if !known {
		trap.Refuse(http.StatusNotFound)

		return
	}

	if r.URL.Path == a.path {
		a.describe(w, r, trap)

		return
	}

	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		trap.Refuse(http.StatusMethodNotAllowed)

		return
	}

	if r.URL.Path == a.path+"/sessions" {
		a.start(w, trap)
	} else {
		a.play(w, r, trap)
	}
}
