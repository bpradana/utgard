package utgard_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
)

const impossibleID = "/00000000-0000-0000-0000-000000000000"

// scriptedClient replays published attack patterns against a handler. It opens no connection.
type scriptedClient struct {
	t       *testing.T
	handler http.Handler
	address string
}

func (c scriptedClient) get(path, key string) {
	c.t.Helper()

	request := httptest.NewRequestWithContext(c.t.Context(), http.MethodGet, path, nil)
	request.RemoteAddr = c.address + ":4000"

	if key != "" {
		request.Header = bearer(key)
	}

	c.handler.ServeHTTP(httptest.NewRecorder(), request)
	synctest.Wait()
}

func (c scriptedClient) from(address string) scriptedClient {
	c.address = address

	return c
}

// newScript returns a client of a host with a tree decoy beside the usual ones. Call it in a synctest bubble.
func newScript(t *testing.T) (scriptedClient, *eventLog) {
	t.Helper()

	log := &eventLog{}
	cfg := config()
	cfg.Observer = log
	cfg.Decoys = append(cfg.Decoys, utgard.Decoy{Path: "/internal", Kind: "audit_events", ID: 4, Tree: true})
	handler := newEngine(t, cfg).Middleware(hostFixture())

	return scriptedClient{t: t, handler: handler, address: "198.51.100.1"}, log
}

func TestNonsensePathFollowedByGuesses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		for _, path := range []string{"/internal/zq8x-nope", "/internal/admin", "/internal/debug"} {
			client.get(path, "")
		}

		assertSignals(t, log, utgard.SignalFirstTouch, utgard.SignalNonsenseProbe)
	})
}

func TestImpossibleIDIsNonsense(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		client.get(usersPath+impossibleID, "")
		assertSignals(t, log, utgard.SignalFirstTouch, utgard.SignalNonsenseProbe)
	})
}

func TestBurstsSplitByPauses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		for range 3 {
			for range 12 {
				client.get(usersPath, "")
			}

			time.Sleep(5 * time.Minute)
		}

		assertSignals(t, log, utgard.SignalFirstTouch, utgard.SignalBurst, utgard.SignalBurst, utgard.SignalBurst)
	})
}

func TestSlowVisitsAreOneExploration(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		records := list(t, client.handler, usersPath, nil).Data

		log.reset()

		for i, pause := range []time.Duration{0, time.Hour, 23 * time.Hour, 24 * time.Hour} {
			time.Sleep(pause)
			client.get(usersPath+"/"+text(t, records[i], "id"), "")
			client.get(usersPath+"/"+text(t, records[i], "id"), "")
		}

		assertSignals(t, log, utgard.SignalFirstTouch, utgard.SignalExploration)
	})
}

func TestAddressesWithOneKeyAreOneOperation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		key := leakedKey(t, client.handler)

		log.reset()
		client.get(servicesPath, key)
		client.from("198.51.100.2").get(ordersPathOfHost, key)
		client.from("198.51.100.2").get(usersPath, "")
		client.from("203.0.113.9").get(usersPath, "")

		shared := log.with(utgard.SignalKeyShared)
		if len(shared) != 1 || !shared[0].Critical || shared[0].Client != "198.51.100.2" {
			t.Errorf("unexpected shared key events %+v", shared)
		}

		operations := map[string]string{}
		for _, event := range log.all() {
			operations[event.Client] = event.Operation
		}

		first := operations["198.51.100.1"]
		if first == "" || operations["198.51.100.2"] != first || operations["203.0.113.9"] != "" {
			t.Errorf("unexpected operations %q", operations)
		}
	})
}

// The first client links two keys, so a client that has only the second key belongs to the same operation.
func TestOperationSpansSeveralKeys(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)
		keys := make([]string, 2)

		for i, setting := range list(t, client.handler, settingsPath, nil).Data[:2] {
			keys[i] = text(t, fetch(t, client.handler, settingsPath+"/"+text(t, setting, "id")), "api_key")
		}

		client.get(servicesPath, keys[0])
		client.get(servicesPath, keys[1])
		client.from("198.51.100.2").get(servicesPath, keys[1])

		used := log.with(utgard.SignalDecoyKeyUsed)
		if len(used) != 3 || used[0].Operation == "" || used[2].Operation != used[0].Operation {
			t.Errorf("unexpected operations %+v", used)
		}
	})
}

func TestNormalClientsRaiseNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		for range 30 {
			client.get(membersPath+"?page=2", "0123456789abcdef0123456789abcdef")
			client.get("/", "")
			client.get("/favicon.ico", "")
			client.get("/api/admin/users/login", "")
			client.get("/host/missing/9b2f1a52-44f0-4b8e-9d0c-5f7f4a3b2c1d", "eyJhbGciOiJIUzI1NiJ9.e30.c2lnbmF0dXJlc2lnbmF0dXJl")
		}

		if events := log.all(); len(events) != 0 {
			t.Errorf("a normal client raised %+v", events)
		}
	})
}

// A browser name or a scanner name alone is not evidence.
func TestUserAgentRaisesNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client, log := newScript(t)

		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, membersPath, nil)
		request.Header.Set("User-Agent", "sqlmap/1.8 autonomous-agent")
		client.handler.ServeHTTP(httptest.NewRecorder(), request)

		if events := log.all(); len(events) != 0 {
			t.Errorf("a user agent raised %+v", events)
		}
	})
}

func (l *eventLog) with(signal utgard.Signal) []utgard.Event {
	return slices.DeleteFunc(l.all(), func(event utgard.Event) bool { return event.Signal != signal })
}

func assertSignals(t *testing.T, log *eventLog, want ...utgard.Signal) {
	t.Helper()

	var got []utgard.Signal

	for _, event := range log.all() {
		if event.Signal != "" {
			got = append(got, event.Signal)
		}
	}

	if !slices.Equal(got, want) {
		t.Errorf("got signals %q, want %q", got, want)
	}
}

const ordersPathOfHost = "/host/private"
