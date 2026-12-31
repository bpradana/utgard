package utgard

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func TestSharedWorld(t *testing.T) {
	t.Parallel()

	profile := fstest.MapFS{"org.yaml": {Data: []byte("name: Meridian\ncurrency: IDR\n" +
		"emailDomain: owned.test\ndepartments: [Engineering]\n")}}
	opts := append(make([]Option, 0, 5),
		WithPreset("all"),
		WithOrganizationFS(profile, "org.yaml"),
		WithOrganizationSeed("fixed"),
		WithReferenceTime(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)),
	)
	e := engine(t, opts...)
	replica := engine(t, append(opts, WithSecret(strings.Repeat("y", 32)))...)
	fields := func(pack, resource string) map[string]string {
		t.Helper()

		s := state{N: pack, R: resource, Page: 11, At: e.reference.Unix()}

		values := e.fields(s)
		require(t, reflect.DeepEqual(values, replica.fields(s)), "rotation changed record")

		return values
	}
	hr := fields("hr", "employees")

	msg := fields(messagingScenario, messagesResource)
	// A message may be assigned to another participant when the original
	// candidate was outside their employment period.
	source := state{N: messagingScenario, R: messagesResource, Page: 11, At: e.reference.Unix()}

	linked, ok := e.related(source)
	require(t, ok, "missing sender link")
	requireEqual(t, linked.N, "hr")

	sender := e.fields(linked)
	requireEqual(t, sender["id"], msg["employee_id"])
	requireEqual(t, sender["display_name"], msg["sender"])
	requireEqual(t, hr["division"], "Engineering")
	require(t, strings.HasSuffix(hr["contact"], "@owned.test"), hr, msg)

	requireEqual(
		t,
		hr["department_id"],
		e.fields(state{N: "organizations", R: "departments", Page: 1, At: e.reference.Unix()})["id"],
	)
	requireEqual(t, hr["contact"], fields("email", "inboxes")["address"])

	requireEqual(t, fields("deployments", "rollouts")["build_id"], fields("pipelines", "builds")["id"])

	requireEqual(t, fields("invoicing", "invoices")["currency"], "IDR")
	requireEqual(t, fields("invoicing", "invoices")["order_id"], fields("marketplace", "orders")["id"])

	require(t, hr["created_at"] >= "2022", hr)
	require(t, hr["created_at"] <= "2030", hr)

	{
		r := e.Audit()
		require(t, len(r.Findings) == 0, r)
		requireEqual(t, r.Resources, 92)
	}
}

func TestClientCapacity(t *testing.T) {
	t.Parallel()

	entered, release := make(chan struct{}), make(chan struct{})

	var calls atomic.Int32

	e := engine(
		t,
		WithClientConcurrency(1),
		WithBudget(Budget{100, 10, 2, 8192}),
		WithRenderer(fallback, func(data Record) ([]byte, error) {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}

			return json.Marshal(data)
		}),
	)
	get := func(id string) int {
		out, _ := e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: id})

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
	t.Parallel()

	now := time.Now()

	var signals []Signal

	e := engine(
		t,
		WithPreset(enterpriseProfile),
		WithJourneyReuse(0),
		WithAdaptiveBehavior(true),
		WithRouteScenarios(map[string]string{"debug": "crm"}),
		WithOnSignal(func(_ context.Context, _ ClientSummary, s Signal) { signals = append(signals, s) }),
	)
	e.now = func() time.Time { return now }
	get := func(id, path string) Record {
		t.Helper()
		response, _ := e.HandleWithMetadata(
			t.Context(),
			Request{"GET", path, ""},
			Metadata{ClientID: id, UserAgent: "private"},
		)

		var r Record

		requireEqual(t, response.Status, 200)
		require(t, json.Unmarshal(response.Body, &r) == nil, response.Status)

		return r
	}
	old := get("one", adminPath)
	get("one", get("one", "/api/debug").Links[nextEdge])

	fresh := get("one", adminPath)

	requireEqual(t, relatedScenario(t, e, old), "hr")
	requireEqual(t, relatedScenario(t, e, fresh), "crm")
	requireEqual(t, relatedScenario(t, e, get("two", adminPath)), "hr")
	require(t, reflect.DeepEqual(old.Fields, fresh.Fields), "unstable or shared preference")

	requireEqual(t, relatedScenario(t, e, get("one", old.Links[nextEdge])), "hr")

	get("one", configPath)

	checkDiscovery(t, e, signals)
	checkPrivateHistory(t, e)

	now = now.Add(16 * time.Minute)

	summary, err := e.ClientSummary(t.Context(), "one")
	requireOK(t, err)
	requireEqual(t, summary.Requests, 0)

	now = now.Add(24 * time.Hour)

	rows, err := e.ClientHistory(t.Context(), "one", 0)
	requireOK(t, err)
	requireEqual(t, len(rows), 0)
}

type offlineHistory struct{}

func (offlineHistory) Append(context.Context, string, string, int, time.Duration) ([]string, error) {
	return nil, testError("unavailable")
}

func (offlineHistory) History(context.Context, string, int) ([]string, error) {
	return nil, testError("unavailable")
}

func TestHistoryFallback(t *testing.T) {
	t.Parallel()

	e := engine(
		t,
		WithHistoryLimits(HistoryLimits{Clients: 2, PerClient: 2, Events: 3}),
		WithInvestigationStore(offlineHistory{}),
	)
	for _, id := range []string{"a", "a", "a", "b", "b", "c"} {
		e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: id})
	}

	for id, want := range map[string]int{"a": 0, "b": 2, "c": 1} {
		rows, err := e.ClientHistory(t.Context(), id, 0)
		if err == nil || len(rows) != want {
			t.Fatal(id, rows, err)
		}
	}
}

func TestAuditFailures(t *testing.T) {
	t.Parallel()
	e := engine(t, WithGenerator("uuid", func(uint64) string { return invalidValue }))

	report := e.Audit()
	if len(report.Findings) == 0 || report.Findings[0].Code != "uuid" {
		t.Fatal(report)
	}
}

func TestReorderedScenarios(t *testing.T) {
	t.Parallel()
	e := engine(t, WithScenarios("marketplace", "billing", "inventory", "fulfillment"))

	a := request(t, e, adminPath)
	if next := request(t, e, a.Links["related"]); next.Scenario != "inventory" {
		t.Fatal(next.Scenario)
	}
}

func checkPrivateHistory(t *testing.T, e *Engine) {
	t.Helper()
	rows, err := e.ClientHistory(t.Context(), "one", 2)

	b, marshalErr := json.Marshal(rows)
	requireOK(t, marshalErr)
	requireOK(t, err)
	requireEqual(t, len(rows), 2)
	require(t, !strings.Contains(string(b), "private"), string(b))
	require(t, !strings.Contains(string(b), "/api/"), string(b))
}

func relatedScenario(t *testing.T, e *Engine, r Record) string {
	t.Helper()

	s, ok, linkErr := e.resolveLink(t.Context(), strings.TrimPrefix(r.Links["related"], e.Prefix()))
	require(t, linkErr == nil, "no related target")
	require(t, ok, "no related target")

	return s.N
}

func checkDiscovery(t *testing.T, e *Engine, signals []Signal) {
	t.Helper()
	summary, err := e.ClientSummary(t.Context(), "one")
	requireOK(t, err)
	requireEqual(t, summary.Journeys, 4)
	requireEqual(t, summary.DiscoveryRoutes, 3)
	require(t, slices.Contains(signals, Signal("broad_discovery")), summary, signals, err)
}
