package redis_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"github.com/bpradana/utgard"
)

const (
	settingsPath = "/api/admin/settings"
	realPath     = "/orders"
	patience     = 5 * time.Second
)

// replica is one engine with its own connection to Redis.
type replica struct {
	engine  *utgard.Engine
	handler http.Handler
	events  chan utgard.Event
}

func newReplica(t *testing.T, address string) replica {
	t.Helper()

	events := make(chan utgard.Event, 1000)

	engine, err := utgard.New(utgard.Config{
		Secret:   []byte(strings.Repeat("replica!", 4)),
		Decoys:   []utgard.Decoy{{Path: settingsPath, Kind: "settings", ID: 1, Issues: true}},
		Store:    connect(t, address),
		Observer: utgard.ObserverFunc(func(_ context.Context, event utgard.Event) { events <- event }),
		Identify: func(r *http.Request) string { return r.Header.Get("X-Client") },
		Decide: func(_ context.Context, event utgard.Event) utgard.Decision {
			if event.Signal != utgard.SignalKeyShared {
				return utgard.Decision{}
			}

			return utgard.Decision{Action: utgard.Block, Until: time.Now().Add(time.Hour)}
		},
	})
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

	host := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })

	return replica{engine: engine, handler: engine.Middleware(host), events: events}
}

func (r replica) get(t *testing.T, path, client, key string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	request.Header.Set("X-Client", client)

	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}

	recorder := httptest.NewRecorder()
	r.handler.ServeHTTP(recorder, request)

	return recorder
}

// leak returns the key in the record with the given position in the list.
func (r replica) leak(t *testing.T, position int) string {
	t.Helper()

	var page struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	err := json.Unmarshal(r.get(t, settingsPath, "reader", "").Body.Bytes(), &page)
	if err != nil || len(page.Data) <= position {
		t.Fatalf("%d settings: %v", len(page.Data), err)
	}

	var record map[string]any

	err = json.Unmarshal(r.get(t, settingsPath+"/"+page.Data[position].ID, "reader", "").Body.Bytes(), &record)
	if err != nil {
		t.Fatal(err)
	}

	key, ok := record["api_key"].(string)
	if !ok {
		t.Fatalf("no key in %v", record)
	}

	return key
}

// await returns the next event of a client with a signal.
func (r replica) await(t *testing.T, client string, signal utgard.Signal) utgard.Event {
	t.Helper()

	timeout := time.After(patience)

	for {
		select {
		case event := <-r.events:
			if event.Client == client && event.Signal == signal {
				return event
			}
		case <-timeout:
			t.Fatalf("no %s for %s", signal, client)
		}
	}
}

func eventually(t *testing.T, limit time.Duration, message string, condition func() bool) {
	t.Helper()

	for deadline := time.Now().Add(limit); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(message)
		}
	}
}

func TestTwoEnginesShareTrackingAndDecisions(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	first, second := newReplica(t, server.Addr()), newReplica(t, server.Addr())
	key := first.leak(t, 0)

	first.get(t, realPath, "alpha", key)
	used := first.await(t, "alpha", utgard.SignalDecoyKeyUsed)

	// The second engine never saw the key or the first client.
	second.get(t, realPath, "beta", key)

	together := second.await(t, "beta", utgard.SignalKeyShared)
	if !together.Critical || together.Operation == "" || together.Operation != used.Operation {
		t.Errorf("operations %q and %q", used.Operation, together.Operation)
	}

	// The second engine blocked beta. The first one learns it from Redis.
	eventually(t, patience, "the decision did not reach the first engine", func() bool {
		return first.get(t, realPath, "beta", "").Code == http.StatusForbidden
	})

	if code := first.get(t, realPath, "alpha", "").Code; code != http.StatusTeapot {
		t.Errorf("another client got %d", code)
	}

	checkPrivate(t, server.Keys(), "alpha", "beta", key)
}

// checkPrivate looks for client references and decoy keys in the names of Redis keys.
func checkPrivate(t *testing.T, names []string, secrets ...string) {
	t.Helper()

	for _, name := range names {
		if !strings.HasPrefix(name, "utgard:") {
			t.Errorf("unexpected key %q", name)
		}

		for _, secret := range secrets {
			if strings.Contains(name, secret) {
				t.Errorf("%q contains %q", name, secret)
			}
		}
	}
}

func TestRedisStopsAndReturns(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	first, second := newReplica(t, server.Addr()), newReplica(t, server.Addr())
	key, other := first.leak(t, 0), first.leak(t, 1)

	first.get(t, realPath, "alpha", key)
	first.await(t, "alpha", utgard.SignalDecoyKeyUsed)
	server.Close()

	// The engine goes on with its own tracking, which already knows alpha.
	first.get(t, realPath, "beta", key)
	first.await(t, "beta", utgard.SignalKeyShared)
	eventually(t, patience, "the outage is not reported", func() bool { return first.engine.Stats().Degraded })

	// Requests do not wait for Redis.
	begin := time.Now()

	for range 100 {
		if code := first.get(t, settingsPath, "gamma", "").Code; code != http.StatusOK {
			t.Fatalf("a decoy answered %d during the outage", code)
		}
	}

	if spent := time.Since(begin); spent > time.Second {
		t.Errorf("100 requests took %v during the outage", spent)
	}

	err := server.Restart()
	if err != nil {
		t.Fatal(err)
	}

	// The engine tries again after 5 seconds, when a client gives it a reason.
	eventually(t, 4*patience, "the engine never returned to Redis", func() bool {
		first.get(t, settingsPath, "gamma", "")

		return !first.engine.Stats().Degraded
	})

	first.get(t, realPath, "delta", other)
	first.await(t, "delta", utgard.SignalDecoyKeyUsed)
	second.get(t, realPath, "epsilon", other)
	second.await(t, "epsilon", utgard.SignalKeyShared)
}
