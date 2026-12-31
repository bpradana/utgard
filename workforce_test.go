package utgard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCompanySettings(t *testing.T) {
	t.Parallel()

	const config = `workforce:
  teamSize: {min: 2, max: 9}
  managementLevels: 4
  promotionRate: 0
  turnoverRate: 1
communications:
  participantCount: {min: 2, max: 8}
  topics: [purchase order]
business:
  customers: 2
  suppliers: 3
  activeProjects: 2
`
	for _, size := range []int{1, 17, 1000000} {
		fs := fstest.MapFS{"company": {Data: []byte(fmt.Sprintf("employees: %d\n%s", size, config))}}
		e := engine(t, WithOrganizationFS(fs, "company"), WithPreset("all"), WithPreviewSeed("demo"))
		o := e.Organization()
		*o.Workforce.TurnoverRate = 0
		o.Communications.Topics[0] = "changed"

		requireEqual(t, *e.Organization().Workforce.TurnoverRate, 1)
		require(t, strings.Contains(e.message("demo", 2), "purchase order"), "mutable profile")

		for _, index := range []uint64{0, nonnegative(size - 1), nonnegative(size / 2)} {
			team := e.teamOf(index)
			require(t, team < e.teamCount(), size, index, team)
			require(t, e.teamStart(team) <= index, size, index, team)
			require(t, e.teamStart(team+1) > index, size, index, team)

			depth := 0
			for j := index; j != 0; j = e.manager(j) {
				depth++
				require(t, depth <= 4, "invalid manager", index, j)
				require(t, e.manager(j) < j, "invalid manager", index, j)
			}
		}

		if report := e.DeepAudit(); len(report.Findings) > 0 {
			t.Fatalf("size %d: %+v", size, report.Findings)
		}
	}
}

func TestCompanyRoundTrip(t *testing.T) {
	t.Parallel()

	for _, shape := range []string{classicProfile, dataProfile, resultProfile} {
		e := engine(
			t,
			WithOrganizationSeed("demo"),
			WithResponseProfile(shape),
			WithScenarios(messagingScenario, "email", "hr"),
			WithClientLimit(500, 500),
		)

		first := request(t, e, adminPath)
		for _, path := range []string{first.Links[nextEdge], first.Links["recent"]} {
			thread := request(t, e, path)
			inbox := request(t, e, thread.Links["email.inboxes"])

			back := request(t, e, inbox.Links["related"])
			requireEqual(t, back.Fields["id"], thread.Fields["id"])
			requireEqual(t, inbox.Fields["conversation_id"], thread.Fields["id"])
			require(
				t,
				slices.Contains(mustAs[[]any](t, thread.Fields["participants"]), inbox.Fields["employee_id"]),
				shape,
				thread,
				inbox,
				back,
			)

			next := thread.Links[messagesResource]
			for range 5 {
				msg := request(t, e, next)

				emp := request(t, e, msg.Links["related"])
				requireEqual(t, msg.Fields["employee_id"], emp.Fields["id"])
				requireEqual(t, msg.Fields["sender"], emp.Fields["display_name"])
				require(t, slices.Contains(mustAs[[]any](t, thread.Fields["participants"]), emp.Fields["id"]), msg, emp)

				{
					end, ok := emp.Fields["terminated_at"].(string)
					require(t, !ok || end > mustAs[string](t, msg.Fields["created_at"]), "inactive sender", msg, emp)
				}

				next = msg.Links[nextEdge]
			}
		}
	}
}

func TestInvalidCompany(t *testing.T) {
	t.Parallel()

	for _, data := range []string{
		"workforce: {teamSize: {min: 3, max: 2}}",
		"workforce: {turnoverRate: .nan}",
		"communications: {participantCount: {min: 2, max: 50}}",
		"business: {customers: -1}",
		"teams: [Ops, OPS]",
	} {
		_, err := New(
			WithDefaultRoutes(),
			WithSecret(strings.Repeat("x", 32)),
			WithOrganizationFS(fstest.MapFS{"o": {Data: []byte(data)}}, "o"),
		)
		if err == nil {
			t.Error(data)
		}
	}
}

func TestAuditRenderedLinks(t *testing.T) {
	t.Parallel()

	e := engine(
		t,
		WithScenarios("hr"),
		WithRenderer(fallback, func(Record) ([]byte, error) { return []byte("{}"), nil }),
	)
	if !slices.ContainsFunc(e.Audit().Findings, func(f Finding) bool { return f.Code == "rendered_links" }) {
		t.Fatal("missing renderer error")
	}
}

func TestAuditRendererCannotRewriteExpectations(t *testing.T) {
	t.Parallel()

	e := engine(t, WithScenarios("hr"), WithRenderer(fallback, func(r Record) ([]byte, error) {
		delete(r.Fields, "id")
		delete(r.Links, nextEdge)

		return json.Marshal(r)
	}))
	if !slices.ContainsFunc(e.Audit().Findings, func(f Finding) bool { return f.Code == "rendered_links" }) {
		t.Fatal("renderer modified audit expectations")
	}
}

func BenchmarkCompany(b *testing.B) {
	for _, size := range []int{480, 1000000} {
		e := engine(
			b,
			WithPreset("all"),
			WithOrganization(Organization{Employees: size, Workforce: Workforce{TeamSize: SizeRange{4, 12}}}),
		)
		for _, item := range []struct{ pack, resource string }{
			{"hr", "employees"},
			{messagingScenario, messagesResource},
			{"pipelines", "builds"},
		} {
			b.Run(fmt.Sprintf("%s/%d", item.pack, size), func(b *testing.B) {
				s := state{N: item.pack, R: item.resource, At: e.reference.Unix()}
				s, _ = e.older(s)

				b.ReportAllocs()

				for b.Loop() {
					s.Page = (s.Page + 1) % nonnegative(size)
					e.values(s)
				}
			})
		}
	}
}

func TestLogPrivacy(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	observer := Slog(slog.New(slog.NewJSONHandler(&buf, nil)))
	observer.Observe(t.Context(), Event{ClientID: "private", UserAgent: "private", ClientRef: "opaque"})

	if strings.Contains(buf.String(), "private") || !strings.Contains(buf.String(), "opaque") {
		t.Fatal(buf.String())
	}
}

func TestSmallCompanyOwnership(t *testing.T) {
	t.Parallel()
	e := engine(
		t,
		WithPreset("all"),
		WithOrganization(Organization{Employees: 1, Business: Business{ActiveProjects: 1}}),
	)
	row := func(pack, key string, page uint64) Record {
		return e.record(state{N: pack, R: key, Page: page, At: e.reference.Unix()}, &Event{}, e.link)
	}
	company := row("organizations", "companies", 0)
	employee := row("hr", "employees", 0)
	vacant := row("organizations", "departments", 1)

	project := row("projects", "projects", 0)
	if !orderedTimes(
		company.Fields["created_at"],
		employee.Fields["created_at"],
	) ||
		company.Fields["status"] != statusActive ||
		vacant.Fields["status"] != "vacant" ||
		vacant.Links["teams"] != "" ||
		project.Fields["status"] != statusActive ||
		project.Links[nextEdge] != "" {
		t.Fatal(company, employee, vacant, project)
	}
}
