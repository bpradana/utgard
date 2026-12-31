package utgard

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLinkedTimeline(t *testing.T) {
	t.Parallel()

	for _, seed := range []string{"demo", "second"} {
		for _, pair := range []struct{ from, to, foreign string }{
			{"reconciliation", "invoicing", "invoice_id"},
			{"analytics", exportsScenario, "dataset_id"},
		} {
			e := engine(t, WithScenarios(pair.from, pair.to), WithPreviewSeed(seed))
			first := request(t, e, adminPath)

			second := request(t, e, first.Links["related"])
			if pair.from == "reconciliation" {
				first, second = second, first
			}

			requireEqual(t, second.Fields[pair.foreign], first.Fields["id"])
			require(
				t,
				mustAs[string](t, second.Fields["created_at"]) >= mustAs[string](t, first.Fields["created_at"]),
				seed,
				first,
				second,
			)
		}
	}
}

func TestSmallWorkforce(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithScenarios("hr", "organizations", messagingScenario),
		WithOrganization(Organization{Employees: 1}),
		WithPreviewSeed("demo"),
	)

	emp := request(t, e, adminPath)
	if emp.Links[nextEdge] != "" || emp.Fields["job_title"] != "Director of Engineering" {
		t.Fatal(emp)
	}

	convo := request(t, e, emp.Links["messaging.conversations"])
	if !slices.Contains(mustAs[[]any](t, convo.Fields["participants"]), emp.Fields["id"]) {
		t.Fatal(convo)
	}

	if a := e.DeepAudit(); len(a.Findings) > 0 {
		t.Fatal(a.Findings)
	}
}

func TestEarlierBusinessDays(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithScenarios(messagingScenario),
		WithReferenceTime(time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)),
		WithOrganization(Organization{Timezone: "America/New_York", Holidays: []string{"2026-03-09"}}),
	)
	start := request(t, e, adminPath)
	recent := request(t, e, start.Links["recent"])

	previous := request(t, e, recent.Links["previous_day"])
	if !strings.HasPrefix(
		mustAs[string](t, recent.Fields["created_at"]),
		"2026-03-06",
	) || !strings.HasPrefix(
		mustAs[string](t, previous.Fields["created_at"]),
		"2026-03-05",
	) {
		t.Fatal(recent, previous)
	}
}

func TestDailyConversation(t *testing.T) {
	t.Parallel()
	e := engine(t, WithScenarios(messagingScenario), WithPreviewSeed("demo"))
	first := request(t, e, adminPath)

	recent := request(t, e, first.Links["recent"])
	if first.Fields["employee_id"] == recent.Fields["employee_id"] ||
		mustAs[string](t, first.Fields["created_at"])[11:] == mustAs[string](t, recent.Fields["created_at"])[11:] {
		t.Fatal(first, recent)
	}

	msg := request(t, e, recent.Links[messagesResource])
	if msg.Fields["conversation_id"] != recent.Fields["id"] || !slices.Contains(
		mustAs[[]any](t, recent.Fields["participants"]),
		msg.Fields["employee_id"],
	) {
		t.Fatal(msg, recent)
	}
}
