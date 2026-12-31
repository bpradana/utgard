package utgard

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestDeploymentCoverage(t *testing.T) {
	for _, preset := range []string{"minimal", "enterprise", "commerce", "platform", "all"} {
		for _, seed := range []string{"north", "south"} {
			e := engine(t, WithPreset(preset), WithOrganizationSeed(seed))

			report := e.Audit()
			if report.Reachable != report.Resources || len(report.Findings) != 0 {
				t.Fatalf("%s/%s: %+v", preset, seed, report)
			}
		}
	}

	e := engine(t, WithScenarios("hr", "warehouses"), WithRoutes("admin"))
	if audit := e.Audit(); audit.Reachable == audit.Resources || len(audit.Findings) == 0 {
		t.Fatal("audit ignored disconnected entry routes")
	}
}

func TestGroupedNavigation(t *testing.T) {
	e := engine(t, WithScenarios("messaging"))
	conversation := request(t, e, request(t, e, "/api/admin").Links["next"])

	message := request(t, e, conversation.Links["messages"])
	for range 5 {
		parent := request(t, e, message.Links["parent"])
		if !reflect.DeepEqual(parent.Fields, conversation.Fields) || message.Fields["conversation_id"] != conversation.Fields["id"] || message.Fields["visibility"] != conversation.Fields["visibility"] {
			t.Fatal(message, parent)
		}

		message = request(t, e, message.Links["next"])
	}

	if message.Fields["conversation_id"] == conversation.Fields["id"] {
		t.Fatal("next conversation expected")
	}
}

func TestBusinessCalendar(t *testing.T) {
	at := time.Date(2032, 6, 18, 0, 0, 0, 0, time.UTC)
	profile := WithOrganization(Organization{Timezone: "Asia/Jakarta", Workdays: []time.Weekday{time.Wednesday}})
	e := engine(t, profile, WithPreset("all"), WithReferenceTime(at))

	later := engine(t, profile, WithPreset("all"), WithReferenceTime(at.AddDate(1, 0, 0)))
	for _, path := range []string{"/api/admin", "/api/backups", "/api/config"} {
		first := request(t, e, path)

		second := request(t, later, path)
		if !reflect.DeepEqual(first.Fields, second.Fields) {
			t.Fatal("historical record drift", path)
		}

		recent := request(t, e, first.Links["recent"])
		fresh := request(t, later, second.Links["recent"])

		stamp, err := time.Parse(time.RFC3339, recent.Fields["created_at"].(string))
		if err != nil || stamp.In(e.zone).Weekday() != time.Wednesday || stamp.After(at) || at.Sub(stamp) > 8*24*time.Hour || recent.Fields["id"] == fresh.Fields["id"] {
			t.Fatal(recent, fresh)
		}
	}

	for i := range uint64(24) {
		fields := func(n, k string) map[string]string { return e.fields(state{N: n, R: k, Page: i, At: at.Unix()}) }

		build, deploy := fields("pipelines", "builds"), fields("deployments", "rollouts")
		if build["id"] != deploy["build_id"] || build["passed_at"] > deploy["created_at"] {
			t.Fatal(build, deploy)
		}

		order, invoice, receipt := fields("marketplace", "orders"), fields("invoicing", "invoices"), fields("invoicing", "receipts")
		if invoice["order_id"] != order["id"] || order["created_at"] > invoice["created_at"] || receipt["invoice_id"] != invoice["id"] || receipt["created_at"] < invoice["paid_at"] || receipt["total"] != invoice["total"] {
			t.Fatal(order, invoice, receipt)
		}
	}
}

func TestWindowOutlivesHistory(t *testing.T) {
	e := engine(t, WithHistoryLimits(HistoryLimits{PerClient: 2}), WithClientLimit(200, 200))
	now := time.Now()
	e.now = func() time.Time { return now }

	for i := range 100 {
		path := "/api/admin"
		if i == 0 {
			path = "/api/config"
		}

		if i == 1 {
			path = "/api/backups"
		}

		e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: "operator"})
	}

	s, err := e.ClientSummary(t.Context(), "operator")
	if err != nil || s.Requests != 100 || s.Journeys != 100 || s.Incomplete || !s.HistoryTruncated || !slices.Contains(s.Signals, Signal("broad_discovery")) || len(s.Evidence) != len(s.Signals) {
		t.Fatal(s, err)
	}

	now = now.Add(5 * time.Minute)

	s, _ = e.ClientSummary(t.Context(), "operator")
	if s.Requests != 100 || slices.Contains(s.Signals, Signal("broad_discovery")) {
		t.Fatal(s)
	}

	now = now.Add(10 * time.Minute)

	s, _ = e.ClientSummary(t.Context(), "operator")
	if s.Requests != 0 {
		t.Fatal(s)
	}
}
