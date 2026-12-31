package utgard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestExplicitOwnership(t *testing.T) {
	secret := WithSecret(strings.Repeat("x", 32))
	for _, opts := range [][]Option{{secret}, {secret, WithRoutes("../admin")}, {secret, WithRoutes("x//y")}, {secret, WithDefaultRoutes(), WithOnHit(blockHit)}} {
		if _, err := New(opts...); err == nil {
			t.Fatal("unsafe configuration")
		}
	}

	e := engine(t, WithBasePath(""), WithRoutes(".env", ".git/config", "wp-login.php", "api/admin", "legacy/"))
	for _, p := range []string{"/.env", "/.git/config", "/wp-login.php", "/api/admin", "/legacy/"} {
		if out, ok := e.Handle(t.Context(), Request{Path: p, Method: "GET"}); !ok || out.Status != 200 {
			t.Fatal(p, out.Status)
		}
	}

	for _, p := range []string{"/api/admin/", "/api/admin/users", "/api/administrator", "/legacy", "/api%2Fadmin", "/api/../api/admin"} {
		r := httptest.NewRequest("PUT", p+"?a=1", strings.NewReader("body"))
		r.Header.Set("X-Test", "same")

		w := httptest.NewRecorder()
		e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			b, err := io.ReadAll(q.Body)
			if err != nil || q != r || string(b) != "body" || q.Method != "PUT" || q.RequestURI != p+"?a=1" || q.Header.Get("X-Test") != "same" {
				t.Fatal(p)
			}

			w.WriteHeader(201)
		})).ServeHTTP(w, r)

		if w.Code != 201 {
			t.Fatal(p, w.Code)
		}
	}
}

func blockHit(context.Context, Event) Decision { return Decision{Action: Block} }

func TestProxyIsolation(t *testing.T) {
	e := engine(t, WithTrustedProxies("192.0.2.0/24"), WithOnHit(blockHit))

	send := func(method, path, forwarded string) int {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = "192.0.2.1:80"
		req.Header.Set("X-Forwarded-For", forwarded)

		w := httptest.NewRecorder()
		e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, req)

		return w.Code
	}
	if send("POST", "/api/admin", "1.2.3.4, 2001:db8::1, 192.0.2.2") != 405 || send("GET", "/checkout", "2001:db8::2") != 403 || send("GET", "/checkout", "2001:db8:1::1") != 204 || send("GET", "/checkout", "1.2.3.4") != 204 {
		t.Fatal("proxy isolation")
	}

	for _, bad := range []string{"", "invalid", "192.0.2.1"} {
		if send("GET", "/api/admin", bad) != 200 || send("GET", "/checkout", bad) != 204 {
			t.Fatal("blocked proxy")
		}
	}

	if send("OPTIONS", "/api/admin", "192.0.3.4") != 405 || send("GET", "/checkout", "192.0.3.4") != 204 {
		t.Fatal("preflight")
	}
}

type brokenDecisions struct{}

func (brokenDecisions) Lookup(context.Context, string) (string, error) { return "", nil }

func (brokenDecisions) Save(context.Context, string, string, time.Duration) error {
	return errors.New("full")
}

func TestCredentialForms(t *testing.T) {
	hits := 0
	e := engine(t, WithHoneytokens("configuration"), WithClientID(metadataID), WithDecisionStore(brokenDecisions{}), WithOnHit(func(_ context.Context, v Event) Decision {
		if v.Kind == "honeytoken_used" {
			hits++
			return Decision{Action: Block}
		}

		return Decision{}
	}))
	a := tokenFor(t, e, "issuer", "/api/config")

	basic := func(s string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte(s)) }
	for _, tc := range []struct {
		header string
		value  string
		query  string
	}{
		{"Authorization", "Bearer " + a, ""}, {"Authorization", "Token " + a, ""}, {"Authorization", basic("u:" + a), ""}, {"Authorization", basic(a + ":p"), ""}, {"Authorization", a, ""}, {"Api-Key", a, ""}, {"X-API-Key", a, "api_key=" + a}, {"", "", "api_key=" + a},
	} {
		prev := hits
		m := Metadata{ClientID: "visitor", RawQuery: tc.query, Header: func(n string) string {
			if n == tc.header {
				return tc.value
			}

			return ""
		}}

		out, ok := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: "/checkout"}, m)
		if !ok || out.Status != 403 || hits != prev+1 {
			t.Fatal(tc.header, out.Status)
		}
	}
}

func tokenFor(t *testing.T, e *Engine, id, path string) string {
	t.Helper()
	out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: path}, Metadata{ClientID: id})

	var r Record
	if json.Unmarshal(out.Body, &r) != nil || r.Fields["api_key"] == nil {
		t.Errorf("missing token %d", out.Status)
		return ""
	}

	return r.Fields["api_key"].(string)
}

func TestTokenPressure(t *testing.T) {
	e := engine(t, WithRoutes("config", "other"), WithScenarios("configuration"), WithHoneytokens("configuration"), WithClientID(metadataID), WithStoreLimits(2, 3, 100), WithClientConcurrency(12), WithClientLimit(20000, 20000), WithOnHit(func(_ context.Context, v Event) Decision {
		if v.Kind == "honeytoken_used" {
			return Decision{Action: Block}
		}

		return Decision{}
	}))
	key := tokenFor(t, e, "user", "/api/config")

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 1000 {
				if tokenFor(t, e, "user", "/api/config") != key {
					t.Error("unstable")
					return
				}
			}
		})
	}

	wg.Wait()

	if len(e.origins.(*memoryState).items) != 1 || tokenFor(t, e, "user", "/api/other") == key {
		t.Fatal("wrong allocation")
	}

	tokenFor(t, e, "second", "/api/config")
	last := tokenFor(t, e, "third", "/api/config")

	n, _ := e.StoreEvictions()
	if n != 1 || key == last {
		t.Fatal(n)
	}

	m := Metadata{ClientID: "visitor", RawQuery: "api_key=" + last}
	for range 2 {
		out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: "/checkout"}, m)
		if out.Status != 403 {
			t.Fatal(out.Status)
		}

		m.RawQuery = ""
	}
}

func TestShortReferences(t *testing.T) {
	store := newMemory(10000)
	a, b := engine(t, WithLinkStore(store), WithScenarios("messaging")), engine(t, WithLinkStore(store), WithScenarios("messaging"))
	get := func(e *Engine, path string) Record {
		out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: path}, Metadata{ClientID: "one"})

		var r Record
		if err := json.Unmarshal(out.Body, &r); err != nil || out.Status != 200 {
			t.Fatal(path, out.Status)
		}

		return r
	}
	a.rps, a.burst = 1000, 1000

	r := get(a, "/api/admin")
	if !reflect.DeepEqual(r, get(b, "/api/admin")) {
		t.Fatal("changed on replica")
	}

	for range 600 {
		path := r.Links["next"]
		if len(path) != len(a.Prefix())+22 {
			t.Fatal(path)
		}

		next := get(a, path)
		if next.Fields["id"] == r.Fields["id"] {
			t.Fatal("pagination loop")
		}

		r = next
	}

	if _, ok := a.decode("bad"); ok {
		t.Fatal("invalid reference")
	}
}

func TestRejectedDiscovery(t *testing.T) {
	var events []Event

	e := engine(t, WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })))

	for _, path := range []string{"/api/admin", "/api/debug", "/api/backups", "/api/config"} {
		for _, method := range []string{"POST", "PUT"} {
			e.HandleWithMetadata(t.Context(), Request{Method: method, Path: path}, Metadata{ClientID: "visitor"})
		}
	}

	s, err := e.ClientSummary(t.Context(), "visitor")
	if err != nil || !slices.Contains(events[0].Signals, Signal("first_touch")) || s.DiscoveryRoutes != 4 || s.Journeys != 0 || !slices.Contains(s.Signals, Signal("repeated_discovery")) {
		t.Fatal(s)
	}
}

func TestProfilesAndExpiry(t *testing.T) {
	for _, profile := range []string{"classic", "result", "data"} {
		e := engine(t, WithResponseProfile(profile), WithJourneyReuse(time.Nanosecond))
		get := func() Record {
			out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: "/api/admin"}, Metadata{ClientID: "a"})

			var rec Record
			if json.Unmarshal(out.Body, &rec) != nil || rec.Fields["id"] == nil || rec.Links["next"] == "" {
				t.Fatal(profile, out.Status)
			}

			return rec
		}

		a, b := get(), get()
		if a.Links["next"] == b.Links["next"] || !reflect.DeepEqual(a.Fields, b.Fields) {
			t.Fatal("reuse expiry")
		}

		request(t, e, a.Links["next"])
	}
}

func TestLinkEviction(t *testing.T) {
	e := engine(t, WithStoreLimits(0, 0, 10))

	first := request(t, e, "/api/admin")
	for range 20 {
		request(t, e, "/api/admin")
	}

	_, count := e.StoreEvictions()

	out, _ := e.Handle(t.Context(), Request{Method: "GET", Path: first.Links["next"]})
	if out.Status != 404 || count == 0 {
		t.Fatal(out.Status, count)
	}
}
