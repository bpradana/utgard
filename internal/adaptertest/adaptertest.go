// Package adaptertest checks that a framework adapter behaves like the net/http middleware.
package adaptertest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bpradana/utgard"
)

// The application under test serves these routes.
const (
	// RealPath answers GET with "real" and POST with the request body.
	RealPath = "/real"
	// FailingPath fails with status 418 through the error handling of the framework.
	FailingPath = "/failing"
	// ChildPath is a real route below a decoy. It answers GET with "child".
	ChildPath = settingsPath + "/login"
	// HostHeader is set to "1" on every response by a middleware that runs before the adapter.
	HostHeader = "X-Host"
)

const (
	settingsPath = "/api/admin/settings"
	servicesPath = "/api/admin/services"
	trapPath     = "/api/access"

	settingsID, servicesID = 1, 2

	clientHeader = "X-Client"
	visitor      = "visitor"
	patience     = 5 * time.Second
)

// Host is the application behind the adapter. Every route handler calls Reached once.
type Host struct {
	Engine *utgard.Engine
	calls  atomic.Int64
}

// Reached counts a request that arrived at a route handler.
func (h *Host) Reached() {
	h.calls.Add(1)
}

// Start serves the application with the adapter on 127.0.0.1 and returns its URL.
type Start func(t *testing.T, host *Host) string

// Serve starts a net/http server for a Start function.
func Serve(t *testing.T, handler http.Handler) string {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server.URL
}

// Run runs every check against the adapter.
func Run(t *testing.T, start Start) {
	t.Helper()

	checks := map[string]func(*testing.T, Start){
		"responses match net/http":      checkResponses,
		"envelopes match net/http":      checkEnvelopes,
		"real requests reach the host":  checkHost,
		"keys on real routes":           checkRealRouteKey,
		"refused clients":               checkRefusal,
		"traps":                         checkTrap,
		"events outlive their requests": checkEvents,
	}

	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, start)
		})
	}
}

// Reference is the net/http application that every adapter must match.
func Reference(t *testing.T, host *Host) string {
	t.Helper()

	mux := http.NewServeMux()
	handle := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			host.Reached()
			handler(w, r)
		})
	}

	handle("GET "+RealPath, func(w http.ResponseWriter, _ *http.Request) { write(w, []byte("real")) })
	handle("POST "+RealPath, Echo)
	handle("GET "+ChildPath, func(w http.ResponseWriter, _ *http.Request) { write(w, []byte("child")) })
	handle("GET "+FailingPath, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })

	decoys := host.Engine.Middleware(mux)

	return Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(HostHeader, "1")
		decoys.ServeHTTP(w, r)
	}))
}

// Echo answers with the request body. It reads the whole body first, because HTTP/1 stops reading when the answer
// starts.
func Echo(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)

		return
	}

	write(w, body)
}

func write(w http.ResponseWriter, body []byte) {
	_, _ = w.Write(body) //nolint:errcheck // The test notices a short body.
}

type eventLog struct {
	lock   sync.Mutex
	events []utgard.Event
}

func (l *eventLog) Observe(_ context.Context, event utgard.Event) {
	l.lock.Lock()
	defer l.lock.Unlock()

	l.events = append(l.events, event)
}

// flush closes the engine and returns all its events.
func (l *eventLog) flush(t *testing.T, engine *utgard.Engine) []utgard.Event {
	t.Helper()

	err := engine.Close(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	l.lock.Lock()
	defer l.lock.Unlock()

	return slices.Clone(l.events)
}

// StopsReading checks that a trap can answer before the end of a streamed body, so a visitor cannot fill the memory.
func StopsReading(t *testing.T, start Start) {
	t.Helper()

	cfg := config()
	cfg.Traps = []utgard.Trap{impatientTrap{}}
	url := start(t, newHost(t, cfg))
	reader, writer := io.Pipe()

	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+trapPath, reader)
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		// The body never ends. The write fails when the test closes the pipe.
		_, _ = writer.Write(make([]byte, impatientLimit)) //nolint:errcheck // See above.
	}()

	client := &http.Client{Timeout: patience}

	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(writer.Close(), response.Body.Close())
	if err != nil || response.StatusCode != http.StatusAccepted {
		t.Errorf("the trap answered %d, %v", response.StatusCode, err)
	}
}

const impatientLimit = 4096

// impatientTrap answers after the first bytes of the body.
type impatientTrap struct{ trap }

func (impatientTrap) Serve(w http.ResponseWriter, r *http.Request, _ utgard.TrapContext) {
	_, err := io.ReadFull(r.Body, make([]byte, impatientLimit))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	w.WriteHeader(http.StatusAccepted)
}

// trap repeats the request body and sets two cookies.
type trap struct{}

func (trap) Paths() []string { return []string{trapPath} }

func (trap) Serve(w http.ResponseWriter, r *http.Request, _ utgard.TrapContext) {
	w.Header().Add("Set-Cookie", "a=1")
	w.Header().Add("Set-Cookie", "b=2")
	w.WriteHeader(http.StatusAccepted)
	Echo(w, r)
}

func config() utgard.Config {
	return utgard.Config{
		Secret: []byte(strings.Repeat("adapter!", 4)),
		Decoys: []utgard.Decoy{
			{Path: settingsPath, Kind: "settings", ID: settingsID, Issues: true},
			{Path: servicesPath, Kind: "services", ID: servicesID, Requires: settingsID},
		},
		Profile: utgard.HostProfile{
			// The host sets HostHeader too. The decoy must replace it, not repeat it.
			Headers: map[string]string{"X-Api-Version": "7", HostHeader: "2"},
			Errors:  map[int]utgard.ErrorResponse{http.StatusNotFound: {Body: `{"error":"missing"}`}},
		},
		Traps: []utgard.Trap{trap{}},
		// A proxy may repeat a header, so Identify must see every value.
		Identify: func(r *http.Request) string { return strings.Join(r.Header.Values(clientHeader), "+") },
	}
}

func newHost(t *testing.T, cfg utgard.Config) *Host {
	t.Helper()

	engine, err := utgard.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()

		err := engine.Close(ctx)
		if err != nil {
			t.Error(err)
		}
	})

	return &Host{Engine: engine}
}
