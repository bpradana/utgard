package utgard

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLinkedTimeline(t *testing.T) {
	for _, seed := range []string{"demo", "second"} {
		for _, pair := range []struct{ from, to, foreign string }{
			{"reconciliation", "invoicing", "invoice_id"},
			{"analytics", "exports", "dataset_id"},
		} {
			e := engine(t, WithScenarios(pair.from, pair.to), WithPreviewSeed(seed))
			a := request(t, e, "/api/admin")

			b := request(t, e, a.Links["related"])
			if pair.from == "reconciliation" {
				a, b = b, a
			}

			if b.Fields[pair.foreign] != a.Fields["id"] || b.Fields["created_at"].(string) < a.Fields["created_at"].(string) {
				t.Fatal(seed, a, b)
			}
		}
	}
}

func TestSmallWorkforce(t *testing.T) {
	e := engine(t, WithScenarios("hr", "organizations", "messaging"), WithOrganization(Organization{Employees: 1}), WithPreviewSeed("demo"))

	emp := request(t, e, "/api/admin")
	if emp.Links["next"] != "" || emp.Fields["job_title"] != "Director of Engineering" {
		t.Fatal(emp)
	}

	convo := request(t, e, emp.Links["messaging.conversations"])
	if !slices.Contains(convo.Fields["participants"].([]any), emp.Fields["id"]) {
		t.Fatal(convo)
	}

	if a := e.DeepAudit(); len(a.Findings) > 0 {
		t.Fatal(a.Findings)
	}
}

func TestEarlierBusinessDays(t *testing.T) {
	e := engine(t, WithScenarios("messaging"), WithReferenceTime(time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)), WithOrganization(Organization{Timezone: "America/New_York", Holidays: []string{"2026-03-09"}}))
	start := request(t, e, "/api/admin")
	recent := request(t, e, start.Links["recent"])

	previous := request(t, e, recent.Links["previous_day"])
	if !strings.HasPrefix(recent.Fields["created_at"].(string), "2026-03-06") || !strings.HasPrefix(previous.Fields["created_at"].(string), "2026-03-05") {
		t.Fatal(recent, previous)
	}
}

func TestDailyConversation(t *testing.T) {
	e := engine(t, WithScenarios("messaging"), WithPreviewSeed("demo"))
	first := request(t, e, "/api/admin")

	recent := request(t, e, first.Links["recent"])
	if first.Fields["employee_id"] == recent.Fields["employee_id"] || first.Fields["created_at"].(string)[11:] == recent.Fields["created_at"].(string)[11:] {
		t.Fatal(first, recent)
	}

	msg := request(t, e, recent.Links["messages"])
	if msg.Fields["conversation_id"] != recent.Fields["id"] || !slices.Contains(recent.Fields["participants"].([]any), msg.Fields["employee_id"]) {
		t.Fatal(msg, recent)
	}
}
