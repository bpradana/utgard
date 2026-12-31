package utgard

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestCredentialObservationDoesNotAddNavigation(t *testing.T) {
	e := engine(t, WithHoneytokens("configuration"))
	m := Metadata{ClientID: "client"}
	req := Request{"GET", "/api/config", ""}
	first, _ := e.HandleWithMetadata(t.Context(), req, m)

	var r Record
	if err := json.Unmarshal(first.Body, &r); err != nil {
		t.Fatal(err)
	}

	m.RawQuery = "api_key=" + r.Fields["api_key"].(string)
	e.HandleWithMetadata(t.Context(), req, m)

	report, err := e.Investigate(t.Context(), m.ClientID)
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
	e := engine(t, WithPreset("enterprise"))
	rec := request(t, e, "/api/admin")
	resp, _ := e.HandleWithMetadata(t.Context(), Request{"HEAD", rec.Links["next"], ""}, Metadata{ClientID: "client"})

	report, err := e.Investigate(t.Context(), "client")
	if resp.Status != 200 || err != nil || len(report.Activity) != 1 || len(report.Activity[0].Offered) > 0 || len(report.Journeys) > 0 {
		t.Fatal(resp.Status, report, err)
	}

	s := report.Summary
	if s.Requests != 1 || s.MaximumDepth != 0 || len(s.Feedback) > 0 || s.Entities != 0 || s.Pages != 0 {
		t.Fatal(s)
	}
}

func TestWindowAndReplaySameCompletionTime(t *testing.T) {
	now := time.Now()
	e := engine(t, WithClock(func() time.Time { return now }), WithResponseHook(func(Request, *Response) { now = now.Add(2 * time.Second) }))
	e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "client"})

	now = now.Add(horizon - time.Second)
	report, err := e.Investigate(t.Context(), "client")

	projected := e.Replay("client", report.Activity, now)
	if err != nil || report.Summary.HistoryTruncated || report.Summary.Requests != 1 || projected.Summary.Requests != 1 {
		t.Fatal(report, projected, err)
	}
}

func TestBurstPreservesNavigation(t *testing.T) {
	now := time.Now()
	e := engine(t, WithClock(func() time.Time { return now }), WithHistoryLimits(HistoryLimits{PerClient: 2}))
	e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "client"})

	for range 25 {
		e.track(t.Context(), &Event{ClientID: "client", Kind: "rate_limited", Method: "GET", Status: 429})
	}

	report, err := e.Investigate(t.Context(), "client")
	if err != nil || len(report.Activity) != 2 || report.Activity[0].Kind != "discovery" || report.Activity[1].Count != 25 {
		t.Fatal(report, err)
	}

	for _, s := range []ClientSummary{report.Summary, e.Replay("client", report.Activity, now).Summary} {
		if s.Requests != 26 || s.HistoryTruncated || !slices.Contains(s.Signals, "budget_pressure") {
			t.Fatal(s)
		}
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

func (r *recoveringStore) UpdateWindow(_ context.Context, _ string, _ time.Duration, update func([]byte) ([]byte, error)) error {
	if r.fail {
		return errors.New("offline")
	}

	next, err := update(r.state)
	if next != nil {
		r.state = next
	}

	return err
}

func TestWindowFailureRetainedAfterRecovery(t *testing.T) {
	store := &recoveringStore{fail: true}
	now := time.Now()
	newReplica := func() *Engine {
		return engine(t, WithClock(func() time.Time { return now }), WithInvestigationStore(store))
	}
	e := newReplica()
	visit := func() {
		e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "client"})
	}
	visit()

	store.fail = false

	visit()

	replica := newReplica()

	s, err := replica.ClientSummary(t.Context(), "client")
	if err != nil || !s.Incomplete {
		t.Fatal(s, err)
	}

	now = now.Add(horizon)

	s, err = replica.ClientSummary(t.Context(), "client")
	if err != nil || s.Incomplete {
		t.Fatal(s, err)
	}
}

func BenchmarkRateLimitedHistory(b *testing.B) {
	now := time.Now()
	e := engine(b, WithClock(func() time.Time { return now }))
	e.HandleWithMetadata(b.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "client"})

	b.ReportAllocs()

	for b.Loop() {
		e.track(b.Context(), &Event{ClientID: "client", Kind: "rate_limited", Method: "GET", Status: 429})
	}

	report, err := e.Investigate(b.Context(), "client")
	if err != nil || report.Summary.Requests != uint64(max(1, b.N+1)) || len(report.Activity) != 2 {
		b.Fatal(report.Summary, err)
	}
}

func TestLateWindowUpdate(t *testing.T) {
	var w window

	a := Activity{Kind: "exploration", Method: "GET", Status: 200, Journey: "j", Scenario: "hr", Depth: 1}
	w.add(a, 1001)
	w.add(a, 1000)
	w.prune(1900)

	s := w.summarize("visitor", Thresholds{}, 1900)
	if s.Requests != 1 || s.Journeys != 1 || w.Interests["hr"].Last != 1001 {
		t.Fatal(s, w.Interests)
	}
}
