package redis_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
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

	event, ok := r.next(client, signal, patience)
	if !ok {
		t.Fatalf("no %s for %s", signal, client)
	}

	return event
}

// settle returns when the engine has recorded every earlier request. It announces a used key before it records the key.
func (r replica) settle(t *testing.T) {
	t.Helper()

	r.get(t, settingsPath, "settle", "")
	r.await(t, "settle", "")
}

// visit sends requests to a decoy and returns the time they took.
func (r replica) visit(t *testing.T, requests int) time.Duration {
	t.Helper()

	begin := time.Now()

	for range requests {
		if code := r.get(t, settingsPath, "gamma", "").Code; code != http.StatusOK {
			t.Fatalf("a decoy answered %d", code)
		}
	}

	return time.Since(begin)
}

// next returns the next event of a client with a signal, and false when none arrives in time.
func (r replica) next(client string, signal utgard.Signal, limit time.Duration) (utgard.Event, bool) {
	timeout := time.After(limit)

	for {
		select {
		case event := <-r.events:
			if event.Client == client && event.Signal == signal {
				return event, true
			}
		case <-timeout:
			return utgard.Event{}, false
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

	// The second engine never saw the key or the first client.
	shared := share(t, first, second)

	if shared.second.Critical || shared.second.Operation == "" || shared.second.Operation != shared.first.Operation {
		t.Errorf("critical is %v, operations %q and %q", shared.second.Critical, shared.first.Operation,
			shared.second.Operation)
	}

	// The second engine blocked its client. The first one learns it from Redis.
	eventually(t, 4*patience, "the decision did not reach the first engine", func() bool {
		return first.get(t, realPath, shared.second.Client, "").Code == http.StatusForbidden
	})

	if code := first.get(t, realPath, shared.first.Client, "").Code; code != http.StatusTeapot {
		t.Errorf("another client got %d", code)
	}

	checkPrivate(t, server.Keys(), shared.first.Client, shared.second.Client, shared.key)
}

// One call on one engine must let the client back in on the other, which learns about it from Redis only.
func TestReleaseReachesTheOtherEngine(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	first, second := newReplica(t, server.Addr()), newReplica(t, server.Addr())
	blocked := share(t, first, second).second.Client

	isRefused := func(engine replica, want bool) func() bool {
		return func() bool {
			return (engine.get(t, realPath, blocked, "").Code == http.StatusForbidden) == want
		}
	}

	// Each engine asks Redis about a client once in 10 seconds.
	const limit = 10*time.Second + 4*patience

	eventually(t, limit, "the second engine does not block", isRefused(second, true))
	eventually(t, limit, "the first engine does not block", isRefused(first, true))

	err := second.engine.Release(t.Context(), blocked)
	if err != nil {
		t.Fatal(err)
	}

	if !isRefused(second, false)() {
		t.Error("the engine that got the call still blocks")
	}

	eventually(t, limit, "the release never arrived", isRefused(first, false))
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
	key := first.leak(t, 0)

	first.get(t, realPath, "alpha", key)
	first.await(t, "alpha", utgard.SignalDecoyKeyUsed)
	before := first.visit(t, 100)
	first.settle(t)
	server.Close()

	// The engine goes on with its own tracking, which already knows alpha.
	first.get(t, realPath, "beta", key)
	first.await(t, "beta", utgard.SignalKeyShared)
	eventually(t, 4*patience, "the outage is not reported", func() bool {
		first.get(t, settingsPath, "gamma", "")

		return first.engine.Stats().Degraded
	})

	// Requests do not wait for Redis. The time before the outage shows how busy this machine is.
	if spent := first.visit(t, 100); spent > 10*before+time.Second {
		t.Errorf("100 requests took %v during the outage and %v before it", spent, before)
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

	share(t, first, second)
}

// sharing is one key that two clients used on two engines.
type sharing struct {
	key           string
	first, second utgard.Event
}

// share uses a new key on both engines until the second one recognizes the client of the first. An engine that gets no
// answer from Redis in 250 ms works alone for 5 seconds, which happens on a busy machine and just after an outage.
// Every attempt has its own key, so what the second engine remembers by itself never counts.
func share(t *testing.T, first, second replica) sharing {
	t.Helper()

	const attempts = 7 // The source has at least 8 settings, and the first one is in use.

	for attempt := 1; attempt <= attempts; attempt++ {
		key, number := first.leak(t, attempt), strconv.Itoa(attempt)

		first.get(t, realPath, "delta"+number, key)
		used := first.await(t, "delta"+number, utgard.SignalDecoyKeyUsed)
		first.settle(t)
		second.get(t, realPath, "epsilon"+number, key)

		event, ok := second.next("epsilon"+number, utgard.SignalKeyShared, patience/2)
		if ok {
			return sharing{key: key, first: used, second: event}
		}
	}

	t.Fatalf("the engines shared nothing in %d attempts", attempts)

	return sharing{}
}
