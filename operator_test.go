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
	t.Parallel()

	var events []Event

	now := time.Now()

	e := engine(
		t,
		WithClock(func() time.Time { return now }),
		WithBudget(Budget{100, 100, 1, 8192}),
		WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })),
	)
	e.tracking <- struct{}{}

	res, handled := e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: testVisitor})
	<-e.tracking

	require(t, handled, res.Status, len(events))
	requireEqual(t, res.Status, 200)
	requireEqual(t, len(events), 2)

	drop, visit := events[0], events[1]
	requireEqual(t, drop.Kind, "history_dropped")
	requireEqual(t, drop.ClientRef, e.ClientRef(testVisitor))
	require(t, drop.Journey != "", events)
	requireEqual(t, drop.Journey, visit.Journey)
	requireEqual(t, drop.Step, visit.Step)
	require(t, drop.Behavior.Incomplete, events)
	require(t, visit.Behavior.Incomplete, events)

	summary, err := e.ClientSummary(t.Context(), testVisitor)
	requireOK(t, err)
	require(t, summary.Incomplete, summary, err)
	requireEqual(t, summary.Requests, 0)

	now = now.Add(horizon + time.Second)

	summary, err = e.ClientSummary(t.Context(), testVisitor)
	requireOK(t, err)
	require(t, !summary.Incomplete, summary, err)
}

func TestOperatorReplayPriming(t *testing.T) {
	t.Parallel()

	now := time.Now()
	e := engine(
		t,
		WithClock(func() time.Time { return now }),
		WithClientLimit(100, 100),
		WithScenarios("configuration"),
	)
	get := func(path string) string {
		t.Helper()
		resp, ok := e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: testVisitor})

		var rec Record

		require(t, ok, resp.Status)
		requireEqual(t, resp.Status, 200)
		require(t, json.Unmarshal(resp.Body, &rec) == nil, resp.Status)

		return rec.Links[nextEdge]
	}

	paths := make([]string, 0, 5)

	path := get(configPath)
	for range 5 {
		paths = append(paths, path)
		path = get(path)
	}

	now = now.Add(14 * time.Minute)

	for _, p := range paths {
		get(p)
	}

	now = now.Add(2 * time.Minute)

	report, err := e.Investigate(t.Context(), testVisitor)
	requireOK(t, err)
	requireEqual(t, len(report.Activity), 11)

	replayed := e.Replay(testVisitor, report.Activity, now)
	for _, s := range []ClientSummary{report.Summary, replayed.Summary} {
		requireEqual(t, s.Revisits, 5)
		requireEqual(t, s.Pages, 0)
		requireEqual(t, s.Requests, 5)
		require(t, !slices.Contains(s.Signals, "systematic_enumeration"), s)
	}
}

func TestOperatorSeenCap(t *testing.T) {
	t.Parallel()

	now := time.Now().Unix()

	writer := window{Seen: map[string]int64{}}
	for i := range 512 {
		writer.Seen["e"+strconv.Itoa(i)] = now
	}

	for range 5 {
		writer.add(Activity{Status: 200, Journey: "one", Edge: nextEdge, EntityRef: "new"}, now)
	}

	s := writer.summarize(testVisitor, Thresholds{}, now)
	if !s.Incomplete || s.Pages != 0 || slices.Contains(s.Signals, "systematic_enumeration") {
		t.Fatal(s)
	}
}

func TestOperatorCredentialOrigin(t *testing.T) {
	t.Parallel()

	var events []Event

	e := engine(
		t,
		WithJourneyReuse(0),
		WithHoneytokens("configuration"),
		WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })),
	)
	metadata := Metadata{ClientID: "issuer"}
	doc, _ := e.HandleWithMetadata(
		t.Context(),
		Request{"GET", configPath, "application/vnd.oai.openapi+json"},
		metadata,
	)
	resp, _ := e.HandleWithMetadata(t.Context(), Request{"GET", configPath, fallback}, metadata)

	var rec Record

	requireEqual(t, doc.Status, 200)
	requireEqual(t, resp.Status, 200)
	require(t, json.Unmarshal(resp.Body, &rec) == nil, doc.Status, resp.Status, len(events))
	requireEqual(t, len(events), 2)
	require(t, events[0].Journey != events[1].Journey, doc.Status, resp.Status, len(events))

	token, ok := rec.Fields["api_key"].(string)
	require(t, ok, "expected credential in JSON only")
	require(t, token != "", "expected credential in JSON only")
	require(t, !strings.Contains(string(doc.Body), token), "expected credential in JSON only")

	metadata.Header = func(k string) string {
		if k == "X-API-Key" {
			return token
		}

		return ""
	}
	{
		_, handled := e.HandleWithMetadata(t.Context(), Request{"GET", "/health", ""}, metadata)
		require(t, !handled, "intercepted host path")
	}

	requireEqual(t, len(events), 3)
	requireEqual(t, events[2].Kind, eventTokenUsed)
	requireEqual(t, events[2].Journey, events[1].Journey)
}

func TestOperatorExpiryAtCapacity(t *testing.T) {
	t.Parallel()

	for _, reference := range []bool{true, false} {
		store := newMemory(2)
		save := func(key string, ttl time.Duration) {
			t.Helper()

			if reference {
				{
					_, err := store.LoadOrStore(t.Context(), key, key, ttl)
					requireOK(t, err)
				}
			} else {
				err := store.Save(t.Context(), key, key, ttl)
				requireOK(t, err)
			}
		}
		save("live", time.Hour)
		save("expired", time.Nanosecond)
		time.Sleep(time.Millisecond)
		save("new", time.Hour)

		{
			got, err := store.Lookup(t.Context(), "live")
			requireOK(t, err)
			requireEqual(t, got, "live")
			requireEqual(t, store.evictions, 0)
		}
	}
}

func TestOperatorRendererPrecedence(t *testing.T) {
	t.Parallel()

	for _, shape := range []string{classicProfile, dataProfile, resultProfile, "auto"} {
		for _, mime := range []string{fallback, "text/plain"} {
			opts := []Option{
				WithResponseProfile(shape),
				WithRenderer(mime, func(Record) ([]byte, error) { return []byte("custom"), nil }),
			}
			for range 2 {
				e := engine(t, opts...)

				resp, _ := e.Handle(t.Context(), Request{"GET", adminPath, mime})
				requireEqual(t, resp.Status, 200)
				requireEqual(t, string(resp.Body), "custom")

				slices.Reverse(opts)
			}
		}
	}
}

func TestOperatorQualifiedEdge(t *testing.T) {
	t.Parallel()

	var events []Event

	e := engine(
		t,
		WithPreset(enterpriseProfile),
		WithObserver(ObserverFunc(func(_ context.Context, v Event) { events = append(events, v) })),
	)
	root := request(t, e, adminPath)
	request(t, e, root.Links["crm.leads"])

	if len(events) != 2 || events[1].Edge != "crm.leads" || events[1].Parent != events[0].Step {
		t.Fatal(events)
	}
}

func TestNegotiationAndMethodBounds(t *testing.T) {
	t.Parallel()

	e := engine(t)
	for header, want := range map[string]string{
		`text/html; foo="a\",b";q=1, application/json;q=0.1`: "text/html",
		`text/html; foo="` + strings.Repeat(",", 33) + `"`:   "text/html",
		strings.Repeat("text/html,", 32) + "text/html":       fallback,
		"text/html;q=0.1, APPLICATION/XML; charset=utf-8":    "application/xml",
		"application/*;q=0.4, text/plain;q=0.8":              "text/plain",
		"*/*":                                                fallback,
		"application/json;q=0, text/csv":                     "text/csv",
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
	t.Parallel()
	e := engine(t, WithResponseHook(func(_ Request, r *Response) { r.Status = 0 }))

	res, _ := e.Handle(t.Context(), Request{methodHead, adminPath, ""})
	if res.Status != 500 || len(res.Body) > 0 {
		t.Fatal(res)
	}
}

func TestSuppressedCredential(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithHoneytokens("configuration"),
		WithResponseHook(func(_ Request, r *Response) { r.Body = []byte("{}") }),
	)
	e.HandleWithMetadata(t.Context(), Request{"GET", configPath, ""}, Metadata{ClientID: testVisitor})

	if len(mustAs[*memoryState](t, e.origins).items) != 0 {
		t.Fatal("origin recorded for hidden token")
	}
}

func TestSignalAfterScenarioExpiry(t *testing.T) {
	t.Parallel()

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

	if !slices.Contains(
		visit("b", nextEdge).Signals,
		"focused_exploration",
	) || slices.Contains(
		visit("b", "again").Signals,
		"focused_exploration",
	) {
		t.Fatal("missed or repeated crossing")
	}
}

func TestOpenAPIProfiles(t *testing.T) {
	t.Parallel()

	for profile, field := range map[string]string{
		classicProfile: "fields", dataProfile: dataProfile, resultProfile: resultProfile,
	} {
		service := engine(t, WithResponseProfile(profile))
		response, ok := service.Handle(t.Context(), Request{"GET", "/api/v0/openapi.json", fallback})
		require(t, ok, profile)
		requireEqual(t, response.Status, 200)

		var spec struct {
			Components struct {
				Schemas map[string]struct {
					Properties map[string]any `json:"properties"`
				} `json:"schemas"`
			} `json:"components"`
		}

		err := json.Unmarshal(response.Body, &spec)
		require(t, err == nil, err)
		require(t, spec.Components.Schemas["Record"].Properties[field] != nil, profile)
	}
}
