package utgard

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestProfilesDeep(t *testing.T) {
	t.Parallel()

	profiles := []string{enterpriseProfile, commerceProfile, platformProfile, "logistics", "financial-services"}

	for index := range 10 {
		seed := fmt.Sprintf("sample-%d", index)

		e := engine(
			t,
			WithPreset("all"),
			WithOrganizationProfile(profiles[index%len(profiles)]),
			WithPreviewSeed(seed),
			WithOrganization(Organization{Holidays: []string{"2023-01-02", "2024-01-01"}}),
		)
		if report := e.DeepAudit(); report.Reachable != 92 || len(report.Findings) != 0 {
			t.Fatalf("%s: %+v", seed, report.Findings)
		}
	}
}

func TestBusinessContradictions(t *testing.T) {
	t.Parallel()

	e := engine(t, WithPreset("all"))
	for _, row := range []struct {
		name  string
		key   string
		field string
	}{
		{"hr", "employees", "team_id"},
		{"devices", "devices", "office"},
		{"invoicing", "invoices", "total"},
		{"deployments", "rollouts", "project_id"},
		{messagingScenario, messagesResource, "conversation_id"},
		{"fulfillment", "deliveries", "order_id"},
		{"esignature", "signatures", "document_id"},
		{"observability", "alerts", "service_id"},
	} {
		s := state{N: row.name, R: row.key, Page: 13, At: e.reference.Unix()}
		v := e.values(s)

		v[row.field] = "wrong"
		if e.validBusiness(s, e.catalog[row.name].Spec.Resources[row.key].Entity, v) {
			t.Errorf("missed %s.%s", row.name, row.field)
		}
	}
}

func TestInvestigationBranches(t *testing.T) {
	t.Parallel()
	e := engine(t, WithPreset(enterpriseProfile), WithAdaptiveBehavior(true), WithClientLimit(100, 100))
	now := time.Now()
	e.now = func() time.Time { return now }
	get := func(path string) Record {
		t.Helper()
		resp, _ := e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: "one"})

		var record Record

		requireEqual(t, resp.Status, 200)
		require(t, json.Unmarshal(resp.Body, &record) == nil, path, resp.Status)

		now = now.Add(time.Second)

		return record
	}
	first := get(adminPath)
	get(first.Links["related"])
	get(first.Links["crm.leads"])

	for range 4 {
		get(first.Links["crm.leads"])
	}

	report, err := e.Investigate(t.Context(), "one")
	requireOK(t, err)
	requireEqual(t, len(report.Journeys), 1)
	requireEqual(t, report.Journeys[0].MissingParents, 0)
	requireEqual(t, report.Journeys[0].Duration, 6*time.Second)

	require(t, slices.Contains(report.Summary.Signals, "repeated_traversal"), report.Summary)
	require(t, report.Summary.Feedback["crm"].Followed != 0, report.Summary)

	requireEqual(t, report.Activity[1].Parent, report.Activity[0].Step)
	requireEqual(t, report.Activity[2].Parent, report.Activity[0].Step)

	previous, current := e.Compare("one", report.Activity, now)
	requireEqual(t, previous.Requests, 0)
	requireEqual(t, current.Requests, 7)

	{
		best, _, _ := e.preference(t.Context(), "two", "organizations")
		requireEqual(t, best, "")
	}
}

func TestPolicyAndHistoryPressure(t *testing.T) {
	t.Parallel()

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	e := engine(
		t,
		WithPreset(enterpriseProfile),
		WithBudget(Budget{100, 100, 1, 8192}),
		WithNavigationPolicy(func(options []string, _ map[string]Interest) string {
			options[0] = invalidValue

			return invalidValue
		}),
		WithOnSignal(func(_ context.Context, s ClientSummary, _ Signal) {
			if s.ClientID == "busy" {
				close(entered)
				<-release
			}
		}),
	)

	go func() {
		defer close(done)

		e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: "busy"})
	}()

	<-entered

	resp, _ := e.HandleWithMetadata(t.Context(), Request{"GET", adminPath, ""}, Metadata{ClientID: "other"})

	close(release)
	<-done

	if resp.Status != 200 {
		t.Fatal(resp.Status)
	}

	if best, _, _ := e.preference(t.Context(), "other", "organizations"); best != "" {
		t.Fatal(best)
	}
}

func TestImmutableOrigin(t *testing.T) {
	t.Parallel()
	e := engine(t, WithHoneytokens("configuration"))
	now := time.Now()
	s := state{ID: "shared", N: "configuration", Exp: now.Add(time.Hour).Unix()}
	token := e.issue(t.Context(), s, "first")
	e.issue(t.Context(), s, "second")
	e.HandleWithMetadata(
		t.Context(),
		Request{"GET", realPath, ""},
		Metadata{ClientID: "second", Header: func(string) string { return token }},
	)

	report, err := e.Investigate(t.Context(), "second")
	if err != nil ||
		len(report.Activity) != 1 ||
		report.Activity[0].OriginRef != e.ClientRef("first") ||
		!slices.Contains(
			report.Summary.Signals,
			"cross_client_credential",
		) {
		t.Fatal(report, err)
	}
}
