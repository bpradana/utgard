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
	profiles := []string{"enterprise", "commerce", "platform", "logistics", "financial-services"}

	for i := range 10 {
		seed := fmt.Sprintf("sample-%d", i)

		e := engine(t, WithPreset("all"), WithOrganizationProfile(profiles[i%len(profiles)]), WithPreviewSeed(seed), WithOrganization(Organization{Holidays: []string{"2023-01-02", "2024-01-01"}}))
		if report := e.DeepAudit(); report.Reachable != 92 || len(report.Findings) != 0 {
			t.Fatalf("%s: %+v", seed, report.Findings)
		}
	}
}

func TestBusinessContradictions(t *testing.T) {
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
		{"messaging", "messages", "conversation_id"},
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
	e := engine(t, WithPreset("enterprise"), WithAdaptiveBehavior(true), WithClientLimit(100, 100))
	now := time.Now()
	e.now = func() time.Time { return now }
	get := func(path string) Record {
		t.Helper()
		resp, _ := e.HandleWithMetadata(t.Context(), Request{"GET", path, ""}, Metadata{ClientID: "one"})

		var r Record
		if resp.Status != 200 || json.Unmarshal(resp.Body, &r) != nil {
			t.Fatal(path, resp.Status)
		}

		now = now.Add(time.Second)

		return r
	}
	first := get("/api/admin")
	get(first.Links["related"])
	get(first.Links["crm.leads"])

	for range 4 {
		get(first.Links["crm.leads"])
	}

	report, err := e.Investigate(t.Context(), "one")
	if err != nil || len(report.Journeys) != 1 || report.Journeys[0].MissingParents != 0 || report.Journeys[0].Duration != 6*time.Second {
		t.Fatal(report, err)
	}

	if !slices.Contains(report.Summary.Signals, "repeated_traversal") || report.Summary.Feedback["crm"].Followed == 0 {
		t.Fatal(report.Summary)
	}

	if report.Activity[1].Parent != report.Activity[0].Step || report.Activity[2].Parent != report.Activity[0].Step {
		t.Fatal("lost branches")
	}

	previous, current := e.Compare("one", report.Activity, now)
	if previous.Requests != 0 || current.Requests != 7 {
		t.Fatal(previous, current)
	}

	if best, _, _ := e.preference(t.Context(), "two", "organizations"); best != "" {
		t.Fatal("leaked preference")
	}
}

func TestPolicyAndHistoryPressure(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	e := engine(t, WithPreset("enterprise"), WithBudget(Budget{100, 100, 1, 8192}), WithNavigationPolicy(func(options []string, _ map[string]Interest) string {
		options[0] = "invalid"
		return "invalid"
	}), WithOnSignal(func(_ context.Context, s ClientSummary, _ Signal) {
		if s.ClientID == "busy" {
			close(entered)
			<-release
		}
	}))

	go func() {
		defer close(done)

		e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "busy"})
	}()

	<-entered

	resp, _ := e.HandleWithMetadata(t.Context(), Request{"GET", "/api/admin", ""}, Metadata{ClientID: "other"})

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
	e := engine(t, WithHoneytokens("configuration"))
	now := time.Now()
	s := state{ID: "shared", N: "configuration", Exp: now.Add(time.Hour).Unix()}
	token := e.issue(t.Context(), s, "first")
	e.issue(t.Context(), s, "second")
	e.HandleWithMetadata(t.Context(), Request{"GET", "/real", ""}, Metadata{ClientID: "second", Header: func(string) string { return token }})

	report, err := e.Investigate(t.Context(), "second")
	if err != nil || len(report.Activity) != 1 || report.Activity[0].OriginRef != e.ClientRef("first") || !slices.Contains(report.Summary.Signals, "cross_client_credential") {
		t.Fatal(report, err)
	}
}
