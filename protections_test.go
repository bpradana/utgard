package utgard

import (
	"context"
	"encoding/base64"
	"encoding/json"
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
	t.Parallel()

	secret := WithSecret(strings.Repeat("x", 32))
	for _, opts := range [][]Option{
		{secret},
		{secret, WithRoutes("../admin")},
		{secret, WithRoutes("x//y")},
		{secret, WithDefaultRoutes(), WithOnHit(blockHit)},
	} {
		{
			_, err := New(opts...)
			require(t, err != nil, "unsafe configuration")
		}
	}

	e := engine(t, WithBasePath(""), WithRoutes(".env", ".git/config", "wp-login.php", "api/admin", "legacy/"))

	for _, p := range []string{"/.env", "/.git/config", "/wp-login.php", adminPath, "/legacy/"} {
		{
			out, ok := e.Handle(t.Context(), Request{Path: p, Method: "GET"})
			require(t, ok, p, out.Status)
			requireEqual(t, out.Status, 200)
		}
	}

	for _, path := range []string{
		"/api/admin/",
		"/api/admin/users",
		"/api/administrator",
		"/legacy",
		"/api%2Fadmin",
		"/api/../api/admin",
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, path+"?a=1", strings.NewReader("body"))
		r.Header.Set("X-Test", "same")

		recorder := httptest.NewRecorder()
		e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			b, err := io.ReadAll(request.Body)
			requireOK(t, err)
			requireEqual(t, request, r)
			requireEqual(t, string(b), "body")
			requireEqual(t, request.Method, http.MethodPut)
			requireEqual(t, request.RequestURI, path+"?a=1")
			requireEqual(t, request.Header.Get("X-Test"), "same")

			w.WriteHeader(http.StatusCreated)
		})).ServeHTTP(recorder, r)

		requireEqual(t, recorder.Code, 201)
	}
}

func blockHit(context.Context, Event) Decision { return Decision{Action: Block} }

func TestProxyIsolation(t *testing.T) {
	t.Parallel()
	e := engine(t, WithTrustedProxies("192.0.2.0/24"), WithOnHit(blockHit))

	send := func(method, path, forwarded string) int {
		req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
		req.RemoteAddr = "192.0.2.1:80"
		req.Header.Set("X-Forwarded-For", forwarded)

		w := httptest.NewRecorder()
		e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})).ServeHTTP(w, req)

		return w.Code
	}
	requireEqual(t, send("POST", adminPath, "1.2.3.4, 2001:db8::1, 192.0.2.2"), 405)
	requireEqual(t, send("GET", "/checkout", "2001:db8::2"), 403)
	requireEqual(t, send("GET", "/checkout", "2001:db8:1::1"), 204)
	requireEqual(t, send("GET", "/checkout", "1.2.3.4"), 204)

	for _, bad := range []string{"", invalidValue, "192.0.2.1"} {
		requireEqual(t, send("GET", adminPath, bad), 200)
		requireEqual(t, send("GET", "/checkout", bad), 204)
	}

	requireEqual(t, send("OPTIONS", adminPath, "192.0.3.4"), 405)
	requireEqual(t, send("GET", "/checkout", "192.0.3.4"), 204)
}

type brokenDecisions struct{}

func (brokenDecisions) Lookup(context.Context, string) (string, error) { return "", nil }

func (brokenDecisions) Save(context.Context, string, string, time.Duration) error {
	return testError("full")
}

func TestCredentialForms(t *testing.T) {
	t.Parallel()

	hits := 0
	e := engine(
		t,
		WithHoneytokens("configuration"),
		WithClientID(metadataID),
		WithDecisionStore(brokenDecisions{}),
		WithOnHit(func(_ context.Context, v Event) Decision {
			if v.Kind == eventTokenUsed {
				hits++

				return Decision{Action: Block}
			}

			return Decision{}
		}),
	)
	first := tokenFor(t, e, "issuer", configPath)

	basic := func(s string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte(s)) }
	for _, tc := range []struct {
		header string
		value  string
		query  string
	}{
		{authorizationHeader, "Bearer " + first, ""},
		{authorizationHeader, "Token " + first, ""},
		{authorizationHeader, basic("u:" + first), ""},
		{authorizationHeader, basic(first + ":p"), ""},
		{authorizationHeader, first, ""},
		{"Api-Key", first, ""},
		{"X-API-Key", first, "api_key=" + first},
		{"", "", "api_key=" + first},
	} {
		prev := hits
		metadata := Metadata{ClientID: testVisitor, RawQuery: tc.query, Header: func(n string) string {
			if n == tc.header {
				return tc.value
			}

			return ""
		}}

		out, ok := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: "/checkout"}, metadata)
		require(t, ok, tc.header, out.Status)
		requireEqual(t, out.Status, 403)
		requireEqual(t, hits, prev+1)
	}
}

func tokenFor(t *testing.T, e *Engine, id, path string) string {
	t.Helper()
	out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: path}, Metadata{ClientID: id})

	var record Record
	if json.Unmarshal(out.Body, &record) != nil || record.Fields["api_key"] == nil {
		t.Errorf("missing token %d", out.Status)

		return ""
	}

	return mustAs[string](t, record.Fields["api_key"])
}

func TestTokenPressure(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithRoutes("config", "other"),
		WithScenarios("configuration"),
		WithHoneytokens("configuration"),
		WithClientID(metadataID),
		WithStoreLimits(2, 3, 100),
		WithClientConcurrency(12),
		WithClientLimit(20000, 20000),
		WithOnHit(func(_ context.Context, v Event) Decision {
			if v.Kind == eventTokenUsed {
				return Decision{Action: Block}
			}

			return Decision{}
		}),
	)
	key := tokenFor(t, e, "user", configPath)

	checkStableToken(t, e, key)

	requireEqual(t, len(mustAs[*memoryState](t, e.origins).items), 1)
	require(t, tokenFor(t, e, "user", "/api/other") != key, "wrong allocation")

	tokenFor(t, e, "second", configPath)
	last := tokenFor(t, e, "third", configPath)

	n, _ := e.StoreEvictions()
	requireEqual(t, n, 1)
	require(t, key != last, n)

	m := Metadata{ClientID: testVisitor, RawQuery: "api_key=" + last}
	for range 2 {
		out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: "/checkout"}, m)
		requireEqual(t, out.Status, 403)

		m.RawQuery = ""
	}
}

func TestShortReferences(t *testing.T) {
	t.Parallel()

	store := newMemory(10000)
	decoy, replica := engine(
		t,
		WithLinkStore(store),
		WithScenarios(messagingScenario),
	), engine(
		t,
		WithLinkStore(store),
		WithScenarios(messagingScenario),
	)
	get := func(e *Engine, path string) Record {
		out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: path}, Metadata{ClientID: "one"})

		var localRecord Record

		err := json.Unmarshal(out.Body, &localRecord)
		requireOK(t, err)
		requireEqual(t, out.Status, 200)

		return localRecord
	}
	decoy.rps, decoy.burst = 1000, 1000

	record := get(decoy, adminPath)
	require(t, reflect.DeepEqual(record, get(replica, adminPath)), "changed on replica")

	for range 600 {
		path := record.Links[nextEdge]
		requireEqual(t, len(path), len(decoy.Prefix())+22)

		next := get(decoy, path)
		require(t, next.Fields["id"] != record.Fields["id"], "pagination loop")

		record = next
	}

	{
		_, ok := decoy.decode("bad")
		require(t, !ok, "invalid reference")
	}
}

func TestRejectedDiscovery(t *testing.T) {
	t.Parallel()

	var events []Event

	e := engine(t, WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })))

	for _, path := range []string{adminPath, "/api/debug", "/api/backups", configPath} {
		for _, method := range []string{"POST", "PUT"} {
			e.HandleWithMetadata(t.Context(), Request{Method: method, Path: path}, Metadata{ClientID: testVisitor})
		}
	}

	summary, err := e.ClientSummary(t.Context(), testVisitor)
	if err != nil || !slices.Contains(
		events[0].Signals,
		Signal("first_touch"),
	) || summary.DiscoveryRoutes != 4 || summary.Journeys != 0 || !slices.Contains(
		summary.Signals,
		Signal("repeated_discovery"),
	) {
		t.Fatal(summary)
	}
}

func TestProfilesAndExpiry(t *testing.T) {
	t.Parallel()

	for _, profile := range []string{classicProfile, resultProfile, dataProfile} {
		e := engine(t, WithResponseProfile(profile), WithJourneyReuse(time.Nanosecond))
		get := func() Record {
			out, _ := e.HandleWithMetadata(
				t.Context(),
				Request{Method: "GET", Path: adminPath},
				Metadata{ClientID: "a"},
			)

			var rec Record
			if json.Unmarshal(out.Body, &rec) != nil || rec.Fields["id"] == nil || rec.Links[nextEdge] == "" {
				t.Fatal(profile, out.Status)
			}

			return rec
		}

		a, b := get(), get()
		if a.Links[nextEdge] == b.Links[nextEdge] || !reflect.DeepEqual(a.Fields, b.Fields) {
			t.Fatal("reuse expiry")
		}

		request(t, e, a.Links[nextEdge])
	}
}

func TestLinkEviction(t *testing.T) {
	t.Parallel()
	e := engine(t, WithStoreLimits(0, 0, 10))

	first := request(t, e, adminPath)
	for range 20 {
		request(t, e, adminPath)
	}

	_, count := e.StoreEvictions()

	out, _ := e.Handle(t.Context(), Request{Method: "GET", Path: first.Links[nextEdge]})
	if out.Status != 404 || count == 0 {
		t.Fatal(out.Status, count)
	}
}

func checkStableToken(t *testing.T, e *Engine, key string) {
	t.Helper()

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 1000 {
				if tokenFor(t, e, "user", configPath) != key {
					t.Error("unstable")

					return
				}
			}
		})
	}

	wg.Wait()
}
