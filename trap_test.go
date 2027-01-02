package utgard_test

import (
	"io"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/bpradana/utgard"
)

const trapPath = "/api/challenge"

type testTrap struct {
	paths []string
	serve func(w http.ResponseWriter, r *http.Request, trap utgard.TrapContext)
}

func (p testTrap) Paths() []string { return p.paths }

func (p testTrap) Serve(w http.ResponseWriter, r *http.Request, trap utgard.TrapContext) {
	p.serve(w, r, trap)
}

func reply(t *testing.T, w io.Writer, body string) {
	t.Helper()

	_, err := io.WriteString(w, body)
	if err != nil {
		t.Error(err)
	}
}

// trapConfig has a trap beside a decoy that only the trap's key unlocks.
func trapConfig(serve func(http.ResponseWriter, *http.Request, utgard.TrapContext)) utgard.Config {
	cfg := config()
	cfg.Traps = []utgard.Trap{testTrap{paths: []string{trapPath, trapPath + "/moves"}, serve: serve}}
	cfg.Decoys[1].Requires = servicesID

	return cfg
}

func TestTrapIssuesAKey(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := trapConfig(func(w http.ResponseWriter, _ *http.Request, trap utgard.TrapContext) {
			key, ok := trap.DecoyKey(servicesID)
			_, unknown := trap.DecoyKey(99)

			if !ok || unknown || len(trap.Key) != 32 || trap.Client != "192.0.2.1" {
				t.Errorf("unexpected context %+v", trap)
			}

			trap.Report(utgard.SignalTrapStarted)
			trap.Report(utgard.SignalTrapWon)
			trap.Report(utgard.SignalDecoyKeyUsed) // A trap cannot forge other signals.

			reply(t, w, key)
		})
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(unreachable(t))
		key := do(handler, http.MethodPost, trapPath+"/moves", nil).Body.String()

		assertSignals(t, log, utgard.SignalTrapStarted, utgard.SignalFirstTouch, utgard.SignalTrapWon)
		list(t, handler, servicesPath, bearer(key))

		if len(log.with(utgard.SignalDecoyKeyUsed)) != 1 {
			t.Error("the trap's key raised no alert")
		}
	})
}

func TestTrapAnswersLikeTheHost(t *testing.T) {
	t.Parallel()

	cfg := trapConfig(func(w http.ResponseWriter, r *http.Request, trap utgard.TrapContext) {
		if r.Method == http.MethodPost {
			reply(t, w, "{}")

			return
		}

		w.Header().Set("Allow", http.MethodPost)
		trap.Refuse(http.StatusMethodNotAllowed)
	})
	cfg.Profile.Headers = map[string]string{"X-Api-Version": "7"}
	cfg.Profile.Errors = map[int]utgard.ErrorResponse{http.StatusMethodNotAllowed: {Body: `{"page":"host"}`}}
	handler := newEngine(t, cfg).Middleware(unreachable(t))

	answered := do(handler, http.MethodPost, trapPath, nil)
	if answered.Header().Get("X-Api-Version") != "7" || answered.Header().Get("Content-Type") != "application/json" {
		t.Errorf("trap headers %v", answered.Header())
	}

	refused := do(handler, http.MethodGet, trapPath, nil)
	if refused.Code != http.StatusMethodNotAllowed || refused.Body.String() != `{"page":"host"}` ||
		refused.Header().Get("X-Api-Version") != "7" || refused.Header().Get("Allow") != http.MethodPost {
		t.Errorf("refusal %d %q %v", refused.Code, refused.Body, refused.Header())
	}
}

func TestTrapFailures(t *testing.T) {
	t.Parallel()

	before := newEngine(t, trapConfig(func(http.ResponseWriter, *http.Request, utgard.TrapContext) {
		panic("trap")
	})).Middleware(unreachable(t))
	after := newEngine(t, trapConfig(func(w http.ResponseWriter, _ *http.Request, _ utgard.TrapContext) {
		reply(t, w, "partial")

		panic("trap")
	})).Middleware(unreachable(t))

	if got := do(before, http.MethodGet, trapPath, nil); got.Code != http.StatusNotFound {
		t.Errorf("a trap that failed before writing returned %d", got.Code)
	}

	if got := do(after, http.MethodGet, trapPath, nil); got.Body.String() != "partial" {
		t.Errorf("a trap that failed after writing returned %q", got.Body)
	}
}

func TestTrapOwnsOnlyItsPaths(t *testing.T) {
	t.Parallel()

	cfg := trapConfig(func(w http.ResponseWriter, _ *http.Request, _ utgard.TrapContext) {
		w.WriteHeader(http.StatusAccepted)
	})
	handler := newEngine(t, cfg).Middleware(teapot())

	for path, want := range map[string]int{
		trapPath:                http.StatusAccepted,
		trapPath + "/moves":     http.StatusAccepted,
		trapPath + "/other":     http.StatusTeapot,
		trapPath + impossibleID: http.StatusTeapot,
	} {
		if got := do(handler, http.MethodGet, path, nil); got.Code != want {
			t.Errorf("%s: %d, want %d", path, got.Code, want)
		}
	}
}

func TestTrapOverlapIsRejected(t *testing.T) {
	t.Parallel()

	for _, paths := range [][]string{nil, {usersPath}, {"/bad/"}, {trapPath, trapPath}} {
		cfg := config()
		cfg.Traps = []utgard.Trap{testTrap{paths: paths, serve: nil}}

		_, err := utgard.New(cfg)
		if err == nil {
			t.Errorf("trap paths %q were accepted", paths)
		}
	}
}

func TestBlockedClientCannotReachATrap(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		cfg := decideConfig(utgard.Block)
		cfg.Traps = []utgard.Trap{testTrap{
			paths: []string{trapPath},
			serve: func(w http.ResponseWriter, _ *http.Request, _ utgard.TrapContext) { w.WriteHeader(http.StatusAccepted) },
		}}
		handler := newEngine(t, cfg).Middleware(teapot())

		assertStatus(t, handler, trapPath, as("mallory", leakedKey(t, handler)), http.StatusAccepted)
		assertStatus(t, handler, trapPath, as("mallory", ""), http.StatusForbidden)
	})
}
