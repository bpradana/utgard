package utgard

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func TestSharedWorld(t *testing.T) {
	profile := fstest.MapFS{"org.yaml": {Data: []byte("name: Meridian\ncurrency: IDR\nemailDomain: owned.test\ndepartments: [Engineering]\n")}}
	opts := []Option{WithPreset("all"), WithOrganizationFS(profile, "org.yaml"), WithOrganizationSeed("fixed"), WithReferenceTime(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))}
	e := engine(t, opts...)
	replica := engine(t, append(opts, WithSecret(strings.Repeat("y", 32)))...)
	fields := func(pack, resource string) map[string]string {
		t.Helper()

		s := state{N: pack, R: resource, Page: 11, At: e.reference.Unix()}

		values := e.fields(s)
		if !reflect.DeepEqual(values, replica.fields(s)) {
			t.Fatal("rotation changed record")
		}

		return values
	}
	hr := fields("hr", "employees")

	msg := fields("messaging", "messages")
	// A message may be assigned to another participant when the original
	// candidate was outside their employment period.
	source := state{N: "messaging", R: "messages", Page: 11, At: e.reference.Unix()}

	linked, ok := e.related(source)
	if !ok || linked.N != "hr" {
		t.Fatal("missing sender link")
	}

	sender := e.fields(linked)
	if sender["id"] != msg["employee_id"] || sender["display_name"] != msg["sender"] || hr["division"] != "Engineering" || !strings.HasSuffix(hr["contact"], "@owned.test") {
		t.Fatal(hr, msg)
	}

	if hr["department_id"] != e.fields(state{N: "organizations", R: "departments", Page: 1, At: e.reference.Unix()})["id"] || hr["contact"] != fields("email", "inboxes")["address"] {
		t.Fatal("inconsistent identity")
	}

	if fields("deployments", "rollouts")["build_id"] != fields("pipelines", "builds")["id"] {
		t.Fatal("wrong build")
	}

	if fields("invoicing", "invoices")["currency"] != "IDR" || fields("invoicing", "invoices")["order_id"] != fields("marketplace", "orders")["id"] {
		t.Fatal("invoicing")
	}

	if hr["created_at"] < "2022" || hr["created_at"] > "2030" {
		t.Fatal(hr)
	}

	if r := e.Audit(); len(r.Findings) > 0 || r.Resources != 92 {
		t.Fatal(r)
	}
}

func TestClientCapacity(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})

	var calls atomic.Int32

	e := engine(t, WithClientConcurrency(1), WithBudget(Budget{100, 10, 2, 8192}), WithRenderer("application/json", func(r Record) ([]byte, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}

		return json.Marshal(r)
	}))
	get := func(id string) int {
		out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: id})
		return out.Status
	}

	done := make(chan int, 1)
	go func() { done <- get("one") }()

	<-entered

	crowded, other := get("one"), get("two")

	close(release)

	if <-done != 200 || crowded != 429 || other != 200 || get("one") != 200 {
		t.Fatal(crowded, other)
	}
}

func TestBehaviorAndAdaptation(t *testing.T) {
	now := time.Now()

	var signals []Signal

	e := engine(t, WithPreset("enterprise"), WithJourneyReuse(0), WithAdaptiveBehavior(true), WithRouteScenarios(map[string]string{"debug": "crm"}), WithOnSignal(func(_ context.Context, _ ClientSummary, s Signal) { signals = append(signals, s) }))
	e.now = func() time.Time { return now }
	get := func(id, path string) Record {
		t.Helper()
		o, _ := e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: id, UserAgent: "private"})

		var r Record
		if o.Status != 200 || json.Unmarshal(o.Body, &r) != nil {
			t.Fatal(o.Status)
		}

		return r
	}
	target := func(r Record) string {
		t.Helper()

		s, ok, _ := e.resolveLink(t.Context(), strings.TrimPrefix(r.Links["related"], e.Prefix()))
		if !ok {
			t.Fatal("no related target")
		}

		return s.N
	}
	old := get("one", "/api/admin")
	get("one", get("one", "/api/debug").Links["next"])

	fresh := get("one", "/api/admin")
	if target(old) != "hr" || target(fresh) != "crm" || target(get("two", "/api/admin")) != "hr" || !reflect.DeepEqual(old.Fields, fresh.Fields) {
		t.Fatal("unstable or shared preference")
	}

	if target(get("one", old.Links["next"])) != "hr" {
		t.Fatal("existing journey changed")
	}

	get("one", "/api/config")

	summary, err := e.ClientSummary(t.Context(), "one")
	if err != nil || summary.Journeys != 4 || summary.DiscoveryRoutes != 3 || !slices.Contains(signals, Signal("broad_discovery")) {
		t.Fatal(summary, signals, err)
	}

	rows, err := e.ClientHistory(t.Context(), "one", 2)

	b, _ := json.Marshal(rows)
	if err != nil || len(rows) != 2 || strings.Contains(string(b), "private") || strings.Contains(string(b), "/api/") {
		t.Fatal(string(b))
	}

	now = now.Add(16 * time.Minute)

	summary, _ = e.ClientSummary(t.Context(), "one")
	if summary.Requests != 0 {
		t.Fatal(summary)
	}

	now = now.Add(24 * time.Hour)

	rows, _ = e.ClientHistory(t.Context(), "one", 0)
	if len(rows) != 0 {
		t.Fatal("expired")
	}
}

type offlineHistory struct{}

func (offlineHistory) Append(context.Context, string, string, int, time.Duration) ([]string, error) {
	return nil, errors.New("unavailable")
}

func (offlineHistory) History(context.Context, string, int) ([]string, error) {
	return nil, errors.New("unavailable")
}

func TestHistoryFallback(t *testing.T) {
	e := engine(t, WithHistoryLimits(HistoryLimits{Clients: 2, PerClient: 2, Events: 3}), WithInvestigationStore(offlineHistory{}))
	for _, id := range []string{"a", "a", "a", "b", "b", "c"} {
		e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: id})
	}

	for id, want := range map[string]int{"a": 0, "b": 2, "c": 1} {
		rows, err := e.ClientHistory(t.Context(), id, 0)
		if err == nil || len(rows) != want {
			t.Fatal(id, rows, err)
		}
	}
}

func TestAuditFailures(t *testing.T) {
	e := engine(t, WithGenerator("uuid", func(uint64) string { return "invalid" }))

	report := e.Audit()
	if len(report.Findings) == 0 || report.Findings[0].Code != "uuid" {
		t.Fatal(report)
	}
}

func TestReorderedScenarios(t *testing.T) {
	e := engine(t, WithScenarios("marketplace", "billing", "inventory", "fulfillment"))

	a := request(t, e, "/api/admin")
	if next := request(t, e, a.Links["related"]); next.Scenario != "inventory" {
		t.Fatal(next.Scenario)
	}
}
