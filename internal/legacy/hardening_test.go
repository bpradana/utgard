package utgard

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestUUID(t *testing.T) {
	t.Parallel()

	valid := regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	seen := map[string]bool{}

	for i := range uint64(200000) {
		id := uuid(i * 0x9e3779b97f4a7c15)
		if !valid.MatchString(id) || id[:8] == id[28:] || seen[id] {
			t.Fatal(id)
		}

		seen[id] = true
	}
}

func TestRouteStability(t *testing.T) {
	t.Parallel()
	decoy := engine(t, WithPreset("all"), WithContinuationPath("records"))

	localDecoy := engine(t, WithPreset("all"), WithContinuationPath("records"))
	for path, want := range map[string]string{
		"admin":         decoy.names[0],
		"config":        "configuration",
		"backups":       "backups",
		exportsScenario: exportsScenario,
	} {
		first := request(t, decoy, "/api/"+path)

		again := request(t, localDecoy, "/api/"+path)
		requireEqual(t, first.Scenario, want)
		require(t, reflect.DeepEqual(first.Fields, again.Fields), path)
		require(t, first.Links[nextEdge] != again.Links[nextEdge], path)

		ref := strings.TrimPrefix(first.Links[nextEdge], "/api/records/")

		raw, err := enc().DecodeString(ref)
		requireOK(t, err)
		require(t, !strings.Contains(string(raw), "Depth"), "readable state")
		require(t, !strings.Contains(string(raw), want), "readable state")

		raw[15] ^= 1
		{
			_, ok := localDecoy.decode(enc().EncodeToString(raw))
			require(t, !ok, "tampered")
		}
	}

	data := `{"N":"organizations"}`
	{
		_, ok := decoy.decode(enc().EncodeToString(append([]byte(data), sign(decoy.secret, data)...)))
		require(t, !ok, "legacy link")
	}
}

func TestProfile(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithRouteScenarios(map[string]string{"admin": messagingScenario}),
		WithEmailDomain("owned.test"),
		WithHeaders(map[string]string{"X-App": "test"}),
		WithResponseHook(func(_ Request, r *Response) {
			if r.Status == 404 {
				r.Body = []byte("missing")
			}
		}),
	)

	out, _ := e.Handle(t.Context(), Request{"GET", adminPath, ""})
	require(t, !strings.Contains(string(out.Body), `"page"`), string(out.Body))
	require(t, !strings.Contains(string(out.Body), `"scenario"`), string(out.Body))
	require(t, strings.Contains(string(out.Body), "conversations"), string(out.Body))
	require(t, strings.HasSuffix(e.generators["faker.email"](0), "@owned.test"), string(out.Body))

	out, _ = e.Handle(t.Context(), Request{"GET", e.Prefix() + "bad", ""})
	requireEqual(t, string(out.Body), "missing")
	requireEqual(t, out.Headers["X-App"], "test")

	out, _ = e.Handle(t.Context(), Request{"GET", adminPath, "application/xml"})

	var doc struct {
		Fields []string `xml:"fields>field"`
	}
	require(t, xml.Unmarshal(out.Body, &doc) == nil, string(out.Body))
	require(t, len(doc.Fields) != 0, string(out.Body))
}

func TestFlood(t *testing.T) {
	t.Parallel()
	e := engine(t, WithBudget(Budget{1, 3, 1, 8192}), WithClientLimit(1, 1))

	link := request(t, e, adminPath).Links[nextEdge]
	for i := range 100 {
		out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: "a"})
		if (i == 0) != (out.Status == 200) {
			t.Fatal(i, out.Status)
		}
	}

	out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", link, ""}, Metadata{ClientID: "b"})
	if out.Status != 200 {
		t.Fatal(out)
	}
}

func TestGuard(t *testing.T) {
	t.Parallel()

	var origin, used, issuer string

	e := engine(
		t,
		WithHoneytokens("configuration"),
		WithAllowlist(func(id string) bool { return id == "internal" }),
		WithClientID(func(_ context.Context, m Metadata) string { return m.Header("X-Test") }),
		WithOnHit(func(_ context.Context, v Event) Decision {
			if v.Kind == eventTokenUsed {
				used = v.Journey
				issuer = v.OriginRef
			} else {
				origin = v.Journey
			}

			return Decision{Action: Block}
		}),
	)
	request := e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	call := func(id, path, token string, want int) string {
		t.Helper()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		req.Header.Set("X-Test", id)
		req.Header.Set(authorizationHeader, "Bearer "+token)

		recorder := httptest.NewRecorder()
		request.ServeHTTP(recorder, req)

		requireEqual(t, recorder.Code, want)

		var r Record
		require(t, want != 200 || json.Unmarshal(recorder.Body.Bytes(), &r) == nil, "json")

		if want == http.StatusOK {
			return mustAs[string](t, r.Fields["api_key"])
		}

		return token
	}
	key := call("one", configPath, "", 200)
	call("one", realPath, "", 403)
	call("two", realPath, "ordinary", 204)
	call("two", realPath, key, 403)

	require(t, key != "", "lost origin")
	require(t, origin != "", "lost origin")
	requireEqual(t, origin, used)
	requireEqual(t, issuer, e.ClientRef("one"))
	require(t, issuer != e.ClientRef("two"), "lost origin")

	require(t, key != call("internal", configPath, "", 200), "reused key")

	call("internal", realPath, key, 204)
}

func TestDelay(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithClientID(metadataID),
		WithDelayLimit(1),
		WithOnHit(func(context.Context, Event) Decision { return Decision{Action: Delay} }),
	)
	metadata := Metadata{ClientID: "a"}
	e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, metadata)

	calls := 0
	e.wait = func(_ context.Context, d time.Duration) error {
		calls++

		if d < 2*time.Second || d > 4*time.Second || len(e.slots) > 0 {
			t.Fatal(d)
		}

		return context.Canceled
	}

	out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", realPath, ""}, metadata)
	if out.Status != 408 || len(e.held) > 0 {
		t.Fatal(out)
	}

	e.held <- struct{}{}

	if _, ok := e.HandleWithMetadata(t.Context(), Request{"GET", realPath, ""}, metadata); ok || calls != 1 {
		t.Fatal("delay overflow")
	}
}

func TestStateLifetime(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithClientID(metadataID),
		WithHoneytokens("configuration"),
		WithOnHit(func(context.Context, Event) Decision { panic("callback failed") }),
	)
	ctx := t.Context()
	store := mustAs[*memoryState](t, e.origins)
	expired := state{ID: "origin", N: "configuration", Exp: time.Now().Add(-time.Hour).Unix()}

	token := e.issue(ctx, expired, "user")

	origin, err := store.Lookup(ctx, e.stateKey("token", token))
	if err != nil || !strings.Contains(origin, "origin") {
		t.Fatal(origin, err)
	}

	metadata := Metadata{ClientID: "user"}
	e.HandleWithMetadata(ctx, Request{"GET", adminPath, ""}, metadata)

	key := e.stateKey("decision", "user")

	err = e.decisions.Save(ctx, key, string(Block), -time.Second)
	if err != nil {
		t.Fatal(err)
	}

	if _, handled := e.HandleWithMetadata(ctx, Request{"GET", realPath, ""}, metadata); handled {
		t.Fatal("expired decision")
	}

	if len(store.items) != 1 {
		t.Fatal("stale state")
	}
}

func TestPeerIdentity(t *testing.T) {
	t.Parallel()
	e := engine(t)
	m := Metadata{PeerIP: "192.0.2.1", Header: func(string) string { return "192.0.2.2" }}
	id := e.identity(t.Context(), m)

	m.Header = nil
	if id == "" || id == m.PeerIP || e.identity(t.Context(), m) != id {
		t.Fatal("untrusted forwarding")
	}

	now := time.Now()
	b, _ := e.reserve("a", now)
	e.release(b)
	b, _ = e.reserve("b", now.Add(6*time.Minute))
	e.release(b)

	if len(e.clients) != 1 {
		t.Fatal("idle buckets")
	}
}

func TestArchiveDates(t *testing.T) {
	t.Parallel()
	e := engine(t, WithScenarios("infrastructure"))

	path := adminPath
	for range 100 {
		record := request(t, e, path)
		if record.Fields["status"] == "archived" {
			if mustAs[string](t, record.Fields["archived_at"]) <= mustAs[string](t, record.Fields["created_at"]) {
				t.Fatal(record.Fields)
			}

			return
		}

		path = record.Links[nextEdge]
	}

	t.Fatal("no archived records")
}

func TestResponseDecisions(t *testing.T) {
	t.Parallel()

	for action, status := range map[Action]int{Throttle: 429, Reauthenticate: 401, Block: 403} {
		e := engine(
			t,
			WithClientID(metadataID),
			WithOnHit(func(context.Context, Event) Decision { return Decision{Action: action} }),
		)
		m := Metadata{ClientID: "known"}
		e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, m)

		for _, path := range []string{realPath, adminPath} {
			out, ok := e.HandleWithMetadata(t.Context(), Request{"POST", path, ""}, m)
			require(t, ok, action, path, out)
			requireEqual(t, out.Status, status)

			if action == Reauthenticate {
				requireEqual(t, out.Headers["WWW-Authenticate"], "Bearer")
			}
		}

		{
			_, handled := e.HandleWithMetadata(t.Context(), Request{"GET", realPath, ""}, Metadata{})
			require(t, !handled, "unidentified client blocked")
		}
	}
}

func TestCustomEnvelope(t *testing.T) {
	t.Parallel()
	e := engine(t, WithRenderer(fallback, func(r Record) ([]byte, error) {
		return json.Marshal(map[string]any{"identifier": r.Fields["id"], "cursor": r.Links[nextEdge]})
	}))
	out, _ := e.Handle(t.Context(), Request{"GET", adminPath, ""})

	var fields map[string]string
	if json.Unmarshal(out.Body, &fields) != nil ||
		fields["identifier"] == "" ||
		!strings.HasPrefix(fields["cursor"], e.Prefix()) {
		t.Fatal(string(out.Body))
	}
}

func TestInvalidConfig(t *testing.T) {
	t.Parallel()

	for _, opt := range []Option{
		WithContinuationPath("v0"),
		WithContinuationPath("../"),
		WithRouteScenarios(map[string]string{"missing": "hr"}),
		WithEmailDomain("x@domain"),
		WithClientLimit(0, 1),
		WithDelayLimit(0),
		WithHoneytokens("unknown"),
	} {
		_, err := New(WithSecret(strings.Repeat("x", 32)), opt)
		if err == nil {
			t.Fatal("accepted invalid configuration")
		}
	}
}

func metadataID(_ context.Context, m Metadata) string { return m.ClientID }
