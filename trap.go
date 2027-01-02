package utgard

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/bpradana/utgard/internal/decoykey"
	"github.com/bpradana/utgard/internal/route"
	"github.com/bpradana/utgard/internal/subkey"
)

var errTrapPaths = errors.New("trap must own at least one path")

// Trap owns extra paths and writes its own responses. It must be safe for concurrent use.
type Trap interface {
	// Paths returns the literal paths to own. The engine reads it once.
	Paths() []string
	// Serve answers a request to one of the paths. The Content-Type and the headers of the host profile are already
	// set. If it panics before writing, the visitor gets the normal 404.
	Serve(w http.ResponseWriter, r *http.Request, trap TrapContext)
}

// TrapContext is what the engine lends to a trap for one request.
type TrapContext struct {
	// Client is the result of Config.Identify.
	Client string
	// Key is a 32-byte key derived for this trap only. It is the same on every replica.
	Key []byte
	// Report sends SignalTrapStarted or SignalTrapWon. It ignores other signals.
	Report func(Signal)
	// DecoyKey returns the current key of a decoy, or false for an unknown ID.
	DecoyKey func(decoy uint16) (string, bool)
	// Refuse answers with the error page of the host profile: 401, 403, 404, 405 or 429. Set an Allow header before a
	// 405 when the path does not accept GET.
	Refuse func(status int)
}

type ownedTrap struct {
	trap Trap
	key  []byte
}

// ownTraps adds the trap paths to owned. A match index beyond the decoys refers to trapOf.
func (e *Engine) ownTraps(cfg Config, owned []route.Collection) ([]route.Collection, error) {
	for _, trap := range cfg.Traps {
		paths := trap.Paths()
		if len(paths) == 0 {
			return nil, errTrapPaths
		}

		key, err := subkey.Derive(cfg.Secret, "utgard/v1/trap/"+paths[0])
		if err != nil {
			return nil, fmt.Errorf("prepare trap %s: %w", paths[0], err)
		}

		for _, path := range paths {
			owned = append(owned, route.Collection{Path: path, Leaf: true})
			e.trapOf = append(e.trapOf, ownedTrap{trap: trap, key: key})
			e.paths = append(e.paths, path)
		}
	}

	return owned, nil
}

func (e *Engine) serveTrap(w http.ResponseWriter, r *http.Request, owner ownedTrap) {
	refused := e.enforce(r)
	if refused != 0 {
		e.write(w, r, e.refused(refused))

		return
	}

	client := e.client(r)
	tracked := &trackedWriter{ResponseWriter: w}

	defer func() {
		if recover() != nil && !tracked.wrote {
			e.write(w, r, e.failure(http.StatusNotFound))
		}
	}()

	key, found := e.findKey(r)
	if found {
		e.report(r, visit{key: key, hasKey: true}, response{})
	}

	e.writeHeaders(w, r, nil)
	keepPrivate(w.Header())
	owner.trap.Serve(tracked, r, TrapContext{
		Client: client,
		Key:    owner.key,
		Report: func(signal Signal) {
			if signal == SignalTrapStarted || signal == SignalTrapWon {
				e.send(observation{event: e.newEvent(r, signal), touch: true})
			}
		},
		DecoyKey: e.trapKey,
		Refuse:   func(status int) { e.write(tracked, r, e.refused(status)) },
	})
}

func (e *Engine) trapKey(id uint16) (string, bool) {
	for _, decoy := range e.decoys {
		if decoy.ID == id {
			return e.issue(id, 0), true
		}
	}

	return "", false
}

// trackedWriter remembers whether a response has started.
type trackedWriter struct {
	http.ResponseWriter

	wrote bool
}

func (w *trackedWriter) WriteHeader(status int) {
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *trackedWriter) Write(body []byte) (int, error) {
	w.wrote = true

	return w.ResponseWriter.Write(body) //nolint:wrapcheck // The trap must see the original error.
}

// Unwrap lets http.ResponseController reach the original writer.
func (w *trackedWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// origin converts a decoded key for an event.
func origin(key decoykey.Key) KeyOrigin {
	return KeyOrigin{Decoy: key.Decoy, Window: key.Window, Record: key.Record}
}
