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
		return e.fields(state{N: "hr", R: "employees", Page: index, At: when.Unix()})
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
