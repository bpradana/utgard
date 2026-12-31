package utgard

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOperatorTrackingSaturation(t *testing.T) {
	var events []Event

	now := time.Now()

	e := engine(t, WithClock(func() time.Time { return now }), WithBudget(Budget{100, 100, 1, 8192}), WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })))
	e.tracking <- struct{}{}

	res, handled := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "visitor"})
	<-e.tracking

	if !handled || res.Status != 200 || len(events) != 2 {
		t.Fatal(res.Status, len(events))
	}

	drop, visit := events[0], events[1]
	if drop.Kind != "history_dropped" || drop.ClientRef != e.ClientRef("visitor") || drop.Journey == "" || drop.Journey != visit.Journey || drop.Step != visit.Step || !drop.Behavior.Incomplete || !visit.Behavior.Incomplete {
		t.Fatal(events)
	}

	s, err := e.ClientSummary(t.Context(), "visitor")
	if err != nil || !s.Incomplete || s.Requests != 0 {
		t.Fatal(s, err)
	}

	now = now.Add(horizon + time.Second)

	s, err = e.ClientSummary(t.Context(), "visitor")
	if err != nil || s.Incomplete {
		t.Fatal(s, err)
	}
}

func TestOperatorReplayPriming(t *testing.T) {
	now := time.Now()
	e := engine(t, WithClock(func() time.Time { return now }), WithClientLimit(100, 100), WithScenarios("configuration"))
	get := func(path string) string {
		t.Helper()
		resp, ok := e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: "visitor"})

		var rec Record
		if !ok || resp.Status != 200 || json.Unmarshal(resp.Body, &rec) != nil {
			t.Fatal(resp.Status)
		}

		return rec.Links["next"]
	}

	var paths []string

	path := get("/api/config")
	for range 5 {
		paths = append(paths, path)
		path = get(path)
	}

	now = now.Add(14 * time.Minute)

	for _, p := range paths {
		get(p)
	}

	now = now.Add(2 * time.Minute)

	report, err := e.Investigate(t.Context(), "visitor")
	if err != nil || len(report.Activity) != 11 {
		t.Fatal(err, len(report.Activity))
	}

	replayed := e.Replay("visitor", report.Activity, now)
	for _, s := range []ClientSummary{report.Summary, replayed.Summary} {
		if s.Revisits != 5 || s.Pages != 0 || s.Requests != 5 || slices.Contains(s.Signals, "systematic_enumeration") {
			t.Fatal(s)
		}
	}
}

func TestOperatorSeenCap(t *testing.T) {
	now := time.Now().Unix()

	w := window{Seen: map[string]int64{}}
	for i := range 512 {
		w.Seen["e"+strconv.Itoa(i)] = now
	}

	for range 5 {
		w.add(Activity{Status: 200, Journey: "one", Edge: "next", EntityRef: "new"}, now)
	}

	s := w.summarize("visitor", Thresholds{}, now)
	if !s.Incomplete || s.Pages != 0 || slices.Contains(s.Signals, "systematic_enumeration") {
		t.Fatal(s)
	}
}

func TestOperatorCredentialOrigin(t *testing.T) {
	var events []Event

	e := engine(t, WithJourneyReuse(0), WithHoneytokens("configuration"), WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })))
	m := Metadata{ClientID: "issuer"}
	doc, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/config", "application/vnd.oai.openapi+json"}, m)
	resp, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/config", "application/json"}, m)

	var rec Record
	if doc.Status != 200 || resp.Status != 200 || json.Unmarshal(resp.Body, &rec) != nil || len(events) != 2 || events[0].Journey == events[1].Journey {
		t.Fatal(doc.Status, resp.Status, len(events))
	}

	token, ok := rec.Fields["api_key"].(string)
	if !ok || token == "" || strings.Contains(string(doc.Body), token) {
		t.Fatal("expected credential in JSON only")
	}

	m.Header = func(k string) string {
		if k == "X-API-Key" {
			return token
		}

		return ""
	}
	if _, handled := e.HandleWithMetadata(t.Context(), Request{"GET", "/health", ""}, m); handled {
		t.Fatal("intercepted host path")
	}

	if len(events) != 3 || events[2].Kind != "honeytoken_used" || events[2].Journey != events[1].Journey {
		t.Fatal("incorrect credential attribution")
	}
}

func TestOperatorExpiryAtCapacity(t *testing.T) {
	for _, reference := range []bool{true, false} {
		store := newMemory(2)
		save := func(key string, ttl time.Duration) {
			t.Helper()

			if reference {
				if _, err := store.LoadOrStore(t.Context(), key, key, ttl); err != nil {
					t.Fatal(err)
				}
			} else if err := store.Save(t.Context(), key, key, ttl); err != nil {
				t.Fatal(err)
			}
		}
		save("live", time.Hour)
		save("expired", time.Nanosecond)
		time.Sleep(time.Millisecond)
		save("new", time.Hour)

		if got, err := store.Lookup(t.Context(), "live"); err != nil || got != "live" || store.evictions != 0 {
			t.Fatal(got, err)
		}
	}
}

func TestOperatorRendererPrecedence(t *testing.T) {
	for _, shape := range []string{"classic", "data", "result", "auto"} {
		for _, mime := range []string{"application/json", "text/plain"} {
			opts := []Option{WithResponseProfile(shape), WithRenderer(mime, func(Record) ([]byte, error) { return []byte("custom"), nil })}
			for range 2 {
				e := engine(t, opts...)

				resp, _ := e.Handle(t.Context(), Request{"GET", "/api/admin", mime})
				if resp.Status != 200 || string(resp.Body) != "custom" {
					t.Fatal(shape, mime, resp.Status)
				}

				slices.Reverse(opts)
			}
		}
	}
}

func TestOperatorQualifiedEdge(t *testing.T) {
	var events []Event

	e := engine(t, WithPreset("enterprise"), WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })))
	root := request(t, e, "/api/admin")
	request(t, e, root.Links["crm.leads"])

	if len(events) != 2 || events[1].Edge != "crm.leads" || events[1].Parent != events[0].Step {
		t.Fatal(events)
	}
}

func TestNegotiationAndMethodBounds(t *testing.T) {
	e := engine(t)
	for header, want := range map[string]string{
		"text/html;q=0.1, APPLICATION/XML; charset=utf-8": "application/xml",
		"application/*;q=0.4, text/plain;q=0.8":           "text/plain",
		"*/*":                                             "application/json",
		"application/json;q=0, text/csv":                  "text/csv",
	} {
		if got := e.mediaType(header); got != want {
			t.Errorf("%s got %s", header, got)
		}
	}

	if observedMethod(strings.Repeat("x", 4096)) != "_OTHER" {
		t.Fatal("unbounded method")
	}
}

func TestInvalidHookStatus(t *testing.T) {
	e := engine(t, WithResponseHook(func(_ Request, r *Response) { r.Status = 0 }))

	res, _ := e.Handle(t.Context(), Request{"HEAD", "/api/admin", ""})
	if res.Status != 500 || len(res.Body) > 0 {
		t.Fatal(res)
	}
}

func TestSuppressedCredential(t *testing.T) {
	e := engine(t, WithHoneytokens("configuration"), WithResponseHook(func(_ Request, r *Response) { r.Body = []byte("{}") }))
	e.HandleWithMetadata(t.Context(), Request{"GET", "/api/config", ""}, Metadata{ClientID: "visitor"})

	if len(e.origins.(*memoryState).items) != 0 {
		t.Fatal("origin recorded for hidden token")
	}
}

func TestSignalAfterScenarioExpiry(t *testing.T) {
	now := time.Now()
	e := engine(t, WithClock(func() time.Time { return now }))
	visit := func(scenario, id string) Event {
		v := Event{Timestamp: now, ClientID: "a", Journey: "one", Scenario: scenario, EntityRef: id, Status: 200}
		e.track(t.Context(), &v)

		return v
	}
	visit("a", "first")

	now = now.Add(time.Minute)

	for i := range 5 {
		visit("b", strconv.Itoa(i))
	}

	now = now.Add(14 * time.Minute)

	if !slices.Contains(visit("b", "next").Signals, "focused_exploration") || slices.Contains(visit("b", "again").Signals, "focused_exploration") {
		t.Fatal("missed or repeated crossing")
	}
}
