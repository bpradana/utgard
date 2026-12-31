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

		if *e.Organization().Workforce.TurnoverRate != 1 || !strings.Contains(e.message("demo", 2), "purchase order") {
			t.Fatal("mutable profile")
		}

		for _, i := range []uint64{0, nonnegative(size - 1), nonnegative(size / 2)} {
			team := e.teamOf(i)
			if team >= e.teamCount() || e.teamStart(team) > i || e.teamStart(team+1) <= i {
				t.Fatal(size, i, team)
			}

			depth := 0
			for j := i; j != 0; j = e.manager(j) {
				depth++
				if depth > 4 || e.manager(j) >= j {
					t.Fatal("invalid manager", i, j)
				}
			}
		}

		if report := e.DeepAudit(); len(report.Findings) > 0 {
			t.Fatalf("size %d: %+v", size, report.Findings)
		}
	}
}

func TestCompanyRoundTrip(t *testing.T) {
	for _, shape := range []string{"classic", "data", "result"} {
		e := engine(t, WithOrganizationSeed("demo"), WithResponseProfile(shape), WithScenarios("messaging", "email", "hr"), WithClientLimit(500, 500))

		first := request(t, e, "/api/admin")
		for _, path := range []string{first.Links["next"], first.Links["recent"]} {
			thread := request(t, e, path)
			inbox := request(t, e, thread.Links["email.inboxes"])

			back := request(t, e, inbox.Links["related"])
			if back.Fields["id"] != thread.Fields["id"] || inbox.Fields["conversation_id"] != thread.Fields["id"] || !slices.Contains(thread.Fields["participants"].([]any), inbox.Fields["employee_id"]) {
				t.Fatal(shape, thread, inbox, back)
			}

			next := thread.Links["messages"]
			for range 5 {
				msg := request(t, e, next)

				emp := request(t, e, msg.Links["related"])
				if msg.Fields["employee_id"] != emp.Fields["id"] || msg.Fields["sender"] != emp.Fields["display_name"] || !slices.Contains(thread.Fields["participants"].([]any), emp.Fields["id"]) {
					t.Fatal(msg, emp)
				}

				if end, ok := emp.Fields["terminated_at"].(string); ok && end <= msg.Fields["created_at"].(string) {
					t.Fatal("inactive sender", msg, emp)
				}

				next = msg.Links["next"]
			}
		}
	}
}

func TestInvalidCompany(t *testing.T) {
	for _, data := range []string{"workforce: {teamSize: {min: 3, max: 2}}", "workforce: {turnoverRate: .nan}", "communications: {participantCount: {min: 2, max: 50}}", "business: {customers: -1}", "teams: [Ops, OPS]"} {
		_, err := New(WithDefaultRoutes(), WithSecret(strings.Repeat("x", 32)), WithOrganizationFS(fstest.MapFS{"o": {Data: []byte(data)}}, "o"))
		if err == nil {
			t.Error(data)
		}
	}
}

func TestAuditRenderedLinks(t *testing.T) {
	e := engine(t, WithScenarios("hr"), WithRenderer("application/json", func(Record) ([]byte, error) { return []byte("{}"), nil }))
	if !slices.ContainsFunc(e.Audit().Findings, func(f Finding) bool { return f.Code == "rendered_links" }) {
		t.Fatal("missing renderer error")
	}
}

func TestAuditRendererCannotRewriteExpectations(t *testing.T) {
	e := engine(t, WithScenarios("hr"), WithRenderer("application/json", func(r Record) ([]byte, error) {
		delete(r.Fields, "id")
		delete(r.Links, "next")

		return json.Marshal(r)
	}))
	if !slices.ContainsFunc(e.Audit().Findings, func(f Finding) bool { return f.Code == "rendered_links" }) {
		t.Fatal("renderer modified audit expectations")
	}
}

func BenchmarkCompany(b *testing.B) {
	for _, size := range []int{480, 1000000} {
		e := engine(b, WithPreset("all"), WithOrganization(Organization{Employees: size, Workforce: Workforce{TeamSize: SizeRange{4, 12}}}))
		for _, item := range []struct{ pack, resource string }{{"hr", "employees"}, {"messaging", "messages"}, {"pipelines", "builds"}} {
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
	var buf bytes.Buffer

	observer := Slog(slog.New(slog.NewJSONHandler(&buf, nil)))
	observer.Observe(t.Context(), Event{ClientID: "private", UserAgent: "private", ClientRef: "opaque"})

	if strings.Contains(buf.String(), "private") || !strings.Contains(buf.String(), "opaque") {
		t.Fatal(buf.String())
	}
}

func TestSmallCompanyOwnership(t *testing.T) {
	e := engine(t, WithPreset("all"), WithOrganization(Organization{Employees: 1, Business: Business{ActiveProjects: 1}}))
	row := func(pack, key string, page uint64) Record {
		return e.record(state{N: pack, R: key, Page: page, At: e.reference.Unix()}, &Event{}, e.link)
	}
	company := row("organizations", "companies", 0)
	employee := row("hr", "employees", 0)
	vacant := row("organizations", "departments", 1)

	project := row("projects", "projects", 0)
	if !orderedTimes(company.Fields["created_at"], employee.Fields["created_at"]) || company.Fields["status"] != "active" || vacant.Fields["status"] != "vacant" || vacant.Links["teams"] != "" || project.Fields["status"] != "active" || project.Links["next"] != "" {
		t.Fatal(company, employee, vacant, project)
	}
}
