package utgard

import (
	"testing"
	"time"
)

func TestConnectedWorkflowHistory(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, established := range []string{"2023-01-01", "2025-12-31"} {
		e := engine(
			t,
			WithPreset("all"),
			WithOrganizationSeed("demo"),
			WithReferenceTime(at),
			WithOrganization(Organization{Established: established}),
		)
		for _, day := range []int64{0, at.AddDate(0, 0, -1).Unix()} {
			for index := range uint64(96) {
				checkWorkflow(t, e, at, day, index, established)
			}
		}
	}
}

const employeeResource = "employees"

func TestEmploymentTimeline(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, rate := range []float64{0, 1} {
		org := Organization{Established: "2023-01-01", Holidays: []string{"2023-01-02"}}
		org.Workforce.TurnoverRate = &rate
		e := engine(t, WithOrganization(org), WithReferenceTime(at), WithOrganizationSeed("demo"))

		for index := range uint64(32) {
			checkEmployment(t, e, at, index, rate)
		}
	}
}

func checkWorkflow(t *testing.T, e *Engine, at time.Time, day int64, index uint64, established string) {
	t.Helper()

	get := func(n, r string) map[string]string {
		return textFields(e.values(state{N: n, R: r, Page: index, Day: day, At: at.Unix()}))
	}
	ordered := func(values ...string) {
		t.Helper()

		for k, v := range values {
			if v == "" || k > 0 && values[k-1] > v || v > at.Format(time.RFC3339) {
				t.Fatalf("established=%s day=%d index=%d: %v", established, day, index, values)
			}
		}
	}
	envelope := get("esignature", "envelopes")
	signer := get("esignature", "signers")
	signature := get("esignature", "signatures")
	ordered(
		envelope["created_at"],
		signer["created_at"],
		signature["created_at"],
		signer["signed_at"],
		signature["signed_at"],
		envelope["signed_at"],
	)

	requireEqual(t, signer["workflow"], envelope["workflow"])
	requireEqual(t, signature["workflow"], envelope["workflow"])

	project := e.fields(state{
		N:    "projects",
		R:    "projects",
		Page: e.entityIndex(entityBuild, entityProject, index),
		At:   at.Unix(),
	})
	build, stage, artifact := get("pipelines", "builds"), get("pipelines", "stages"), get("pipelines", "artifacts")
	rollout, revision := get("deployments", "rollouts"), get("deployments", "revisions")
	ordered(
		project["created_at"],
		build["committed_at"],
		build["created_at"],
		stage["created_at"],
		stage[stage["status"]+"_at"],
		build[build["status"]+"_at"],
		artifact["created_at"],
		rollout["created_at"],
		revision["created_at"],
	)

	requireEqual(t, build["trigger"], stage["trigger"])
	requireEqual(t, build["trigger"], artifact["trigger"])
	requireEqual(t, build["status"], stage["status"])
	requireEqual(t, (revision["status"] == "released"), (rollout["status"] == "deployed"))
}

func checkEmployment(t *testing.T, e *Engine, at time.Time, index uint64, rate float64) {
	t.Helper()

	employee := func(when time.Time) map[string]string {
		return e.fields(state{N: "hr", R: employeeResource, Page: index, At: when.Unix()})
	}

	value := employee(at)
	if e.employeeRole(index) != roleMember {
		requireEqual(t, value["created_at"], "2023-01-03T08:00:00Z")
		requireEqual(t, value["status"], statusEmployed)

		return
	}

	if rate == 0 {
		require(t, value["status"] != "terminated", value)
		requireEqual(t, value["terminated_at"], "")

		return
	}

	end, err := time.Parse(time.RFC3339, value["terminated_at"])
	requireOK(t, err)
	require(t, employee(end.Add(-time.Second))["status"] != "terminated", err, value)
	requireEqual(t, employee(end)["terminated_at"], value["terminated_at"])
	requireEqual(t, employee(at.AddDate(1, 0, 0))["terminated_at"], value["terminated_at"])
}

func TestPersonnelHistory(t *testing.T) {
	t.Parallel()

	rate := 1.0
	org := Organization{Employees: 5, Workforce: Workforce{TurnoverRate: &rate}, Timezone: "America/New_York"}
	service := engine(t, WithScenarios("hr"), WithOrganization(org), WithPreviewSeed("demo"))

	for _, resource := range []string{"reviews", "benefits"} {
		for index := range uint64(32) {
			view := state{N: "hr", R: resource, Page: index, At: service.reference.Unix()}
			checkPersonnelHistory(t, service, view)
		}
	}
}

func checkPersonnelHistory(t *testing.T, service *Engine, view state) {
	t.Helper()

	staff := view
	staff.R = employeeResource
	employee := service.fields(staff)

	for range 3 {
		record := service.fields(view)
		requireEqual(t, record["employee_id"], employee["id"])
		require(t, record["created_at"] >= employee["created_at"], employee, record)

		if end := employee["terminated_at"]; end != "" {
			require(t, record["created_at"] < end, employee, record)
			require(t, record["completed_at"] < end && record["status"] != "scheduled", employee, record)
		}

		older, ok := service.older(view)
		if !ok {
			break
		}

		view = older
	}
}

func TestMailboxTenure(t *testing.T) {
	t.Parallel()

	rate := 1.0
	org := Organization{Employees: 5, Workforce: Workforce{TurnoverRate: &rate}}

	service := engine(t, WithScenarios("email", "hr"), WithOrganization(org), WithPreviewSeed("demo"))
	for index := range uint64(32) {
		view := state{N: "email", Page: index, At: service.reference.Unix()}
		checkMailbox(t, service, view)
	}
}

func checkMailbox(t *testing.T, service *Engine, view state) {
	t.Helper()

	row := businessRow{engine: service, view: view, fields: nil}
	employee := row.lookup("hr", employeeResource, view.Page)
	inbox := row.lookup("email", "inboxes", view.Page)
	thread := row.lookup("email", "threads", view.Page)
	draft := row.lookup("email", "drafts", view.Page)
	ordered := orderedTimes(employee["created_at"], inbox["created_at"], thread["created_at"], draft["created_at"])
	require(t, ordered, inbox, thread, draft)

	if employee["terminated_at"] != nil {
		requireEqual(t, inbox["status"], "disabled")
		requireEqual(t, draft["status"], "draft")
		require(t, orderedTimes(draft["created_at"], employee["terminated_at"]), employee, draft)
	}

	row.fields = thread
	require(t, row.validPersonnel(entityEmailThreads), thread)
	thread["created_at"] = "2000-01-01T00:00:00Z"
	require(t, !row.validPersonnel(entityEmailThreads), thread)
}

func TestExportLifecycle(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service := engine(t, WithPreset("all"), WithReferenceTime(at))

	for index := range uint64(32) {
		view := state{N: "analytics", R: "datasets", Page: index, At: at.Unix()}
		requireEqual(t, service.fields(view)["status"], "ready")
		view.N, view.R = exportsScenario, "files"
		file := service.fields(view)
		requireEqual(t, file["status"], "expired")

		for _, resource := range []string{exportsScenario, "jobs"} {
			view.R = resource
			row := service.fields(view)
			requireEqual(t, row["format"], file["format"])
			requireEqual(t, row["completed_at"], file["created_at"])
			requireEqual(t, row["dataset_id"], file["dataset_id"])
		}
	}
}
