package utgard

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestCredentialObservationDoesNotAddNavigation(t *testing.T) {
	t.Parallel()
	e := engine(t, WithHoneytokens("configuration"))
	metadata := Metadata{ClientID: testClient}
	req := Request{"GET", configPath, ""}
	first, _ := e.HandleWithMetadata(t.Context(), req, metadata)

	var record Record

	err := json.Unmarshal(first.Body, &record)
	if err != nil {
		t.Fatal(err)
	}

	metadata.RawQuery = "api_key=" + mustAs[string](t, record.Fields["api_key"])
	e.HandleWithMetadata(t.Context(), req, metadata)

	report, err := e.Investigate(t.Context(), metadata.ClientID)
	if err != nil || report.Summary.Requests != 2 || report.Summary.HoneytokenUses != 1 || len(report.Activity) != 3 {
		t.Fatal(report, err)
	}

	steps := 0
	for _, j := range report.Journeys {
		steps += len(j.Steps)
	}

	if steps != 2 {
		t.Fatal(report.Journeys)
	}
}

func TestHEADIsNotContentDelivery(t *testing.T) {
	t.Parallel()
	e := engine(t, WithPreset(enterpriseProfile))
	rec := request(t, e, adminPath)
	resp, _ := e.HandleWithMetadata(
		t.Context(),
		Request{methodHead, rec.Links[nextEdge], ""},
		Metadata{ClientID: testClient},
	)

	report, err := e.Investigate(t.Context(), testClient)
	requireEqual(t, resp.Status, 200)
	requireOK(t, err)
	requireEqual(t, len(report.Activity), 1)
	require(t, len(report.Activity[0].Offered) == 0, resp.Status, report, err)
	require(t, len(report.Journeys) == 0, resp.Status, report, err)

	s := report.Summary
	requireEqual(t, s.Requests, 1)
	requireEqual(t, s.MaximumDepth, 0)
	require(t, len(s.Feedback) == 0, s)
	requireEqual(t, s.Entities, 0)
	requireEqual(t, s.Pages, 0)
}

func TestWindowAndReplaySameCompletionTime(t *testing.T) {
	t.Parallel()

	now := time.Now()
	e := engine(
		t,
		WithClock(func() time.Time { return now }),
		WithResponseHook(func(Request, *Response) { now = now.Add(2 * time.Second) }),
	)
	e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: testClient})

	now = now.Add(horizon - time.Second)
	report, err := e.Investigate(t.Context(), testClient)

	projected := e.Replay(testClient, report.Activity, now)
	if err != nil ||
		report.Summary.HistoryTruncated ||
		report.Summary.Requests != 1 ||
		projected.Summary.Requests != 1 {
		t.Fatal(report, projected, err)
	}
}

func TestBurstPreservesNavigation(t *testing.T) {
	t.Parallel()

	now := time.Now()
	e := engine(t, WithClock(func() time.Time { return now }), WithHistoryLimits(HistoryLimits{PerClient: 2}))
	e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: testClient})

	for range 25 {
		e.track(t.Context(), &Event{ClientID: testClient, Kind: eventRateLimited, Method: "GET", Status: 429})
	}

	report, err := e.Investigate(t.Context(), testClient)
	requireOK(t, err)
	requireEqual(t, len(report.Activity), 2)
	requireEqual(t, report.Activity[0].Kind, "discovery")
	requireEqual(t, report.Activity[1].Count, 25)

	for _, s := range []ClientSummary{report.Summary, e.Replay(testClient, report.Activity, now).Summary} {
		requireEqual(t, s.Requests, 26)
		require(t, !s.HistoryTruncated, s)
		require(t, slices.Contains(s.Signals, "budget_pressure"), s)
	}
}

type recoveringStore struct {
	fail  bool
	state []byte
	rows  []string
}

func (r *recoveringStore) Append(_ context.Context, _, record string, _ int, _ time.Duration) ([]string, error) {
	r.rows = append(r.rows, record)

	return r.rows, nil
}

func (r *recoveringStore) History(context.Context, string, int) ([]string, error) { return r.rows, nil }

func (r *recoveringStore) UpdateWindow(_ context.Context, _ string, _ time.Duration,
	update func([]byte) ([]byte, error),
) error {
	if r.fail {
		return testError("offline")
	}

	next, err := update(r.state)
	if next != nil {
		r.state = next
	}

	return err
}

func TestWindowFailureRetainedAfterRecovery(t *testing.T) {
	t.Parallel()

	store := &recoveringStore{fail: true}
	now := time.Now()
	newReplica := func() *Engine {
		return engine(t, WithClock(func() time.Time { return now }), WithInvestigationStore(store))
	}
	e := newReplica()
	visit := func() {
		e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: testClient})
	}
	visit()

	store.fail = false

	visit()

	replica := newReplica()

	summary, err := replica.ClientSummary(t.Context(), testClient)
	if err != nil || !summary.Incomplete {
		t.Fatal(summary, err)
	}

	now = now.Add(horizon)

	summary, err = replica.ClientSummary(t.Context(), testClient)
	if err != nil || summary.Incomplete {
		t.Fatal(summary, err)
	}
}

func BenchmarkRateLimitedHistory(b *testing.B) {
	now := time.Now()
	e := engine(b, WithClock(func() time.Time { return now }))
	e.HandleWithMetadata(b.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: testClient})

	b.ReportAllocs()

	for b.Loop() {
		e.track(b.Context(), &Event{ClientID: testClient, Kind: eventRateLimited, Method: "GET", Status: 429})
	}

	report, err := e.Investigate(b.Context(), testClient)
	if err != nil || report.Summary.Requests != uint64(max(1, b.N+1)) || len(report.Activity) != 2 {
		b.Fatal(report.Summary, err)
	}
}

func TestLateWindowUpdate(t *testing.T) {
	t.Parallel()

	var writer window

	a := Activity{Kind: "exploration", Method: "GET", Status: 200, Journey: "j", Scenario: "hr", Depth: 1}
	writer.add(a, 1001)
	writer.add(a, 1000)
	writer.prune(1900)

	s := writer.summarize(testVisitor, Thresholds{}, 1900)
	if s.Requests != 1 || s.Journeys != 1 || writer.Interests["hr"].Last != 1001 {
		t.Fatal(s, writer.Interests)
	}
}

func TestAnonymousUndeliveredOffers(t *testing.T) {
	t.Parallel()

	e := engine(t)

	for _, event := range []Event{
		{Method: methodHead, Status: 200},
		{Method: "GET", Status: 503},
		{Method: "GET", Status: 200, Kind: eventLinkStoreFailed},
	} {
		event.Offered = []string{"messaging"}
		e.track(t.Context(), &event)
		requireEqual(t, len(event.Offered), 0)
	}
}

func TestFailureMappedToSuccess(t *testing.T) {
	t.Parallel()

	e := engine(t, WithPreset(enterpriseProfile),
		WithRenderer("application/x-test-failure", func(Record) ([]byte, error) { return nil, testError("unavailable") }),
		WithResponseHook(func(_ Request, response *Response) { response.Status = 200 }),
	)
	first := request(t, e, adminPath)
	response, _ := e.HandleWithMetadata(t.Context(),
		Request{"GET", first.Links[nextEdge], "application/x-test-failure"}, Metadata{ClientID: testClient})
	requireEqual(t, response.Status, 200)

	report, err := e.Investigate(t.Context(), testClient)
	requireOK(t, err)
	requireEqual(t, report.Summary.Requests, 1)
	requireEqual(t, len(report.Activity), 1)
	requireEqual(t, report.Activity[0].Kind, eventRenderFailed)
	requireEqual(t, len(report.Activity[0].Offered), 0)
	requireEqual(t, report.Summary.MaximumDepth, 0)
	requireEqual(t, len(report.Journeys), 0)
	requireEqual(t, len(report.Summary.Feedback), 0)
}
