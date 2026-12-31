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
	a := engine(t, WithPreset("all"), WithContinuationPath("records"))

	b := engine(t, WithPreset("all"), WithContinuationPath("records"))
	for path, want := range map[string]string{"admin": a.names[0], "config": "configuration", "backups": "backups", "exports": "exports"} {
		first := request(t, a, "/api/"+path)

		again := request(t, b, "/api/"+path)
		if first.Scenario != want || !reflect.DeepEqual(first.Fields, again.Fields) || first.Links["next"] == again.Links["next"] {
			t.Fatal(path)
		}

		ref := strings.TrimPrefix(first.Links["next"], "/api/records/")

		raw, err := enc.DecodeString(ref)
		if err != nil || strings.Contains(string(raw), "Depth") || strings.Contains(string(raw), want) {
			t.Fatal("readable state")
		}

		raw[15] ^= 1
		if _, ok := b.decode(enc.EncodeToString(raw)); ok {
			t.Fatal("tampered")
		}
	}

	data := `{"N":"organizations"}`
	if _, ok := a.decode(enc.EncodeToString(append([]byte(data), sign(a.secret, data)...))); ok {
		t.Fatal("legacy link")
	}
}

func TestProfile(t *testing.T) {
	e := engine(t, WithRouteScenarios(map[string]string{"admin": "messaging"}), WithEmailDomain("owned.test"), WithHeaders(map[string]string{"X-App": "test"}), WithResponseHook(func(_ Request, r *Response) {
		if r.Status == 404 {
			r.Body = []byte("missing")
		}
	}))

	out, _ := e.Handle(t.Context(), Request{"GET", "/api/admin", ""})
	if strings.Contains(string(out.Body), `"page"`) || strings.Contains(string(out.Body), `"scenario"`) || !strings.Contains(string(out.Body), "conversations") || !strings.HasSuffix(e.generators["faker.email"](0), "@owned.test") {
		t.Fatal(string(out.Body))
	}

	out, _ = e.Handle(t.Context(), Request{"GET", e.Prefix() + "bad", ""})
	if string(out.Body) != "missing" || out.Headers["X-App"] != "test" {
		t.Fatal(out)
	}

	out, _ = e.Handle(t.Context(), Request{"GET", "/api/admin", "application/xml"})

	var doc struct {
		Fields []string `xml:"fields>field"`
	}
	if xml.Unmarshal(out.Body, &doc) != nil || len(doc.Fields) == 0 {
		t.Fatal(string(out.Body))
	}
}

func TestFlood(t *testing.T) {
	e := engine(t, WithBudget(Budget{1, 3, 1, 8192}), WithClientLimit(1, 1))

	link := request(t, e, "/api/admin").Links["next"]
	for i := range 100 {
		out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "a"})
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
	var origin, used, issuer string

	e := engine(t, WithHoneytokens("configuration"), WithAllowlist(func(id string) bool { return id == "internal" }), WithClientID(func(_ context.Context, m Metadata) string { return m.Header("X-Test") }), WithOnHit(func(_ context.Context, v Event) Decision {
		if v.Kind == "honeytoken_used" {
			used = v.Journey
			issuer = v.OriginRef
		} else {
			origin = v.Journey
		}

		return Decision{Action: Block}
	}))
	h := e.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	call := func(id, path, token string, want int) string {
		t.Helper()

		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-Test", id)
		req.Header.Set("Authorization", "Bearer "+token)

		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		if w.Code != want {
			t.Fatal(path, w.Code)
		}

		var r Record
		if want == 200 && json.Unmarshal(w.Body.Bytes(), &r) != nil {
			t.Fatal("json")
		}

		token, _ = r.Fields["api_key"].(string)

		return token
	}
	key := call("one", "/api/config", "", 200)
	call("one", "/real", "", 403)
	call("two", "/real", "ordinary", 204)
	call("two", "/real", key, 403)

	if key == "" || origin == "" || origin != used || issuer != e.ClientRef("one") || issuer == e.ClientRef("two") {
		t.Fatal("lost origin")
	}

	if key == call("internal", "/api/config", "", 200) {
		t.Fatal("reused key")
	}

	call("internal", "/real", key, 204)
}

func TestDelay(t *testing.T) {
	e := engine(t, WithClientID(metadataID), WithDelayLimit(1), WithOnHit(func(context.Context, Event) Decision { return Decision{Action: Delay} }))
	m := Metadata{ClientID: "a"}
	e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, m)

	calls := 0
	e.wait = func(_ context.Context, d time.Duration) error {
		calls++

		if d < 2*time.Second || d > 4*time.Second || len(e.slots) > 0 {
			t.Fatal(d)
		}

		return context.Canceled
	}

	out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/real", ""}, m)
	if out.Status != 408 || len(e.held) > 0 {
		t.Fatal(out)
	}

	e.held <- struct{}{}

	if _, ok := e.HandleWithMetadata(t.Context(), Request{"GET", "/real", ""}, m); ok || calls != 1 {
		t.Fatal("delay overflow")
	}
}

func TestStateLifetime(t *testing.T) {
	e := engine(t, WithClientID(metadataID), WithHoneytokens("configuration"), WithOnHit(func(context.Context, Event) Decision { panic("callback failed") }))
	ctx := t.Context()
	store := e.origins.(*memoryState)
	expired := state{ID: "origin", N: "configuration", Exp: time.Now().Add(-time.Hour).Unix()}

	token := e.issue(ctx, expired, "user")
	if origin, err := store.Lookup(ctx, e.stateKey("token", token)); err != nil || !strings.Contains(origin, "origin") {
		t.Fatal(origin, err)
	}

	m := Metadata{ClientID: "user"}
	e.HandleWithMetadata(ctx, Request{"GET", "/api/admin", ""}, m)

	key := e.stateKey("decision", "user")
	if err := e.decisions.Save(ctx, key, string(Block), -time.Second); err != nil {
		t.Fatal(err)
	}

	if _, handled := e.HandleWithMetadata(ctx, Request{"GET", "/real", ""}, m); handled {
		t.Fatal("expired decision")
	}

	if len(store.items) != 1 {
		t.Fatal("stale state")
	}
}

func TestPeerIdentity(t *testing.T) {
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
	e := engine(t, WithScenarios("infrastructure"))

	path := "/api/admin"
	for range 100 {
		r := request(t, e, path)
		if r.Fields["status"] == "archived" {
			if r.Fields["archived_at"].(string) <= r.Fields["created_at"].(string) {
				t.Fatal(r.Fields)
			}

			return
		}

		path = r.Links["next"]
	}

	t.Fatal("no archived records")
}

func TestResponseDecisions(t *testing.T) {
	for action, status := range map[Action]int{Throttle: 429, Reauthenticate: 401, Block: 403} {
		e := engine(t, WithClientID(metadataID), WithOnHit(func(context.Context, Event) Decision { return Decision{Action: action} }))
		m := Metadata{ClientID: "known"}
		e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, m)

		for _, path := range []string{"/real", "/api/admin"} {
			out, ok := e.HandleWithMetadata(t.Context(), Request{"POST", path, ""}, m)
			if !ok || out.Status != status {
				t.Fatal(action, path, out)
			}
		}

		if _, handled := e.HandleWithMetadata(t.Context(), Request{"GET", "/real", ""}, Metadata{}); handled {
			t.Fatal("unidentified client blocked")
		}
	}
}

func TestCustomEnvelope(t *testing.T) {
	e := engine(t, WithRenderer("application/json", func(r Record) ([]byte, error) {
		return json.Marshal(map[string]any{"identifier": r.Fields["id"], "cursor": r.Links["next"]})
	}))
	out, _ := e.Handle(t.Context(), Request{"GET", "/api/admin", ""})

	var fields map[string]string
	if json.Unmarshal(out.Body, &fields) != nil || fields["identifier"] == "" || !strings.HasPrefix(fields["cursor"], e.Prefix()) {
		t.Fatal(string(out.Body))
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, opt := range []Option{WithContinuationPath("v0"), WithContinuationPath("../"), WithRouteScenarios(map[string]string{"missing": "hr"}), WithEmailDomain("x@domain"), WithClientLimit(0, 1), WithDelayLimit(0), WithHoneytokens("unknown")} {
		if _, err := New(WithSecret(strings.Repeat("x", 32)), opt); err == nil {
			t.Fatal("accepted invalid configuration")
		}
	}
}

func metadataID(_ context.Context, m Metadata) string { return m.ClientID }
