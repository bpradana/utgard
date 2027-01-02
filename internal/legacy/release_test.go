package utgard

import (
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestDeploymentCoverage(t *testing.T) {
	t.Parallel()

	for _, preset := range []string{"minimal", enterpriseProfile, commerceProfile, platformProfile, "all"} {
		for _, seed := range []string{"north", "south"} {
			e := engine(t, WithPreset(preset), WithOrganizationSeed(seed))

			report := e.Audit()
			if report.Reachable != report.Resources || len(report.Findings) != 0 {
				t.Fatalf("%s/%s: %+v", preset, seed, report)
			}
		}
	}

	e := engine(t, WithScenarios("hr", "warehouses"), WithRoutes("admin"))
	{
		audit := e.Audit()
		require(t, audit.Reachable != audit.Resources, "audit ignored disconnected entry routes")
		require(t, len(audit.Findings) != 0, "audit ignored disconnected entry routes")
	}
}

func TestGroupedNavigation(t *testing.T) {
	t.Parallel()
	e := engine(t, WithScenarios(messagingScenario))
	conversation := request(t, e, request(t, e, adminPath).Links[nextEdge])

	message := request(t, e, conversation.Links[messagesResource])
	for range 5 {
		parent := request(t, e, message.Links["parent"])
		if !reflect.DeepEqual(
			parent.Fields,
			conversation.Fields,
		) ||
			message.Fields["conversation_id"] != conversation.Fields["id"] ||
			message.Fields["visibility"] != conversation.Fields["visibility"] {
			t.Fatal(message, parent)
		}

		message = request(t, e, message.Links[nextEdge])
	}

	if message.Fields["conversation_id"] == conversation.Fields["id"] {
		t.Fatal("next conversation expected")
	}
}

func TestBusinessCalendar(t *testing.T) {
	t.Parallel()

	at := time.Date(2032, 6, 18, 0, 0, 0, 0, time.UTC)
	profile := WithOrganization(Organization{Timezone: "Asia/Jakarta", Workdays: []time.Weekday{time.Wednesday}})
	e := engine(t, profile, WithPreset("all"), WithReferenceTime(at))

	later := engine(t, profile, WithPreset("all"), WithReferenceTime(at.AddDate(1, 0, 0)))
	for _, path := range []string{adminPath, "/api/backups", configPath} {
		first := request(t, e, path)

		second := request(t, later, path)
		require(t, reflect.DeepEqual(first.Fields, second.Fields), "historical record drift", path)

		recent := request(t, e, first.Links["recent"])
		fresh := request(t, later, second.Links["recent"])

		stamp, err := time.Parse(time.RFC3339, mustAs[string](t, recent.Fields["created_at"]))
		requireOK(t, err)
		requireEqual(t, stamp.In(e.zone).Weekday(), time.Wednesday)
		require(t, !stamp.After(at), recent, fresh)
		require(t, at.Sub(stamp) <= 8*24*time.Hour, recent, fresh)
		require(t, recent.Fields["id"] != fresh.Fields["id"], recent, fresh)
	}

	for i := range uint64(24) {
		fields := func(n, k string) map[string]string { return e.fields(state{N: n, R: k, Page: i, At: at.Unix()}) }

		build, deploy := fields("pipelines", "builds"), fields("deployments", "rollouts")
		requireEqual(t, build["id"], deploy["build_id"])
		require(t, build["passed_at"] <= deploy["created_at"], build, deploy)

		order := fields("marketplace", "orders")
		invoice := fields("invoicing", "invoices")
		receipt := fields("invoicing", "receipts")

		requireEqual(t, invoice["order_id"], order["id"])
		require(t, order["created_at"] <= invoice["created_at"], order, invoice, receipt)
		requireEqual(t, receipt["invoice_id"], invoice["id"])
		require(t, receipt["created_at"] >= invoice["paid_at"], order, invoice, receipt)
		requireEqual(t, receipt["total"], invoice["total"])
	}
}

func TestWindowOutlivesHistory(t *testing.T) {
	t.Parallel()
	e := engine(t, WithHistoryLimits(HistoryLimits{PerClient: 2}), WithClientLimit(200, 200))
	now := time.Now()
	e.now = func() time.Time { return now }

	for index := range 100 {
		path := adminPath
		if index == 0 {
			path = configPath
		}

		if index == 1 {
			path = "/api/backups"
		}

		e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: "operator"})
	}

	summary, err := e.ClientSummary(t.Context(), "operator")
	requireOK(t, err)
	requireEqual(t, summary.Requests, 100)
	requireEqual(t, summary.Journeys, 3)
	require(t, !summary.Incomplete, summary, err)
	require(t, summary.HistoryTruncated, summary, err)
	require(t, slices.Contains(summary.Signals, Signal("broad_discovery")), summary, err)
	requireEqual(t, len(summary.Evidence), len(summary.Signals))

	now = now.Add(5 * time.Minute)

	summary, err = e.ClientSummary(t.Context(), "operator")
	requireOK(t, err)
	requireEqual(t, summary.Requests, 100)
	require(t, !slices.Contains(summary.Signals, Signal("broad_discovery")), summary)

	now = now.Add(10 * time.Minute)

	summary, err = e.ClientSummary(t.Context(), "operator")
	requireOK(t, err)
	requireEqual(t, summary.Requests, 0)
}
