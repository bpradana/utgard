package utgard

import (
	"testing"
	"time"
)

func TestConnectedWorkflowHistory(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, established := range []string{"2023-01-01", "2025-12-31"} {
		e := engine(t, WithPreset("all"), WithOrganizationSeed("demo"), WithReferenceTime(at), WithOrganization(Organization{Established: established}))
		for _, day := range []int64{0, at.AddDate(0, 0, -1).Unix()} {
			for i := range uint64(96) {
				get := func(n, r string) map[string]string {
					return textFields(e.values(state{N: n, R: r, Page: i, Day: day, At: at.Unix()}))
				}
				ordered := func(values ...string) {
					t.Helper()

					for k, v := range values {
						if v == "" || k > 0 && values[k-1] > v || v > at.Format(time.RFC3339) {
							t.Fatalf("established=%s day=%d index=%d: %v", established, day, i, values)
						}
					}
				}
				envelope, signer, signature := get("esignature", "envelopes"), get("esignature", "signers"), get("esignature", "signatures")
				ordered(envelope["created_at"], signer["created_at"], signature["created_at"], signer["signed_at"], signature["signed_at"], envelope["signed_at"])

				if signer["workflow"] != envelope["workflow"] || signature["workflow"] != envelope["workflow"] {
					t.Fatal("workflow mismatch", envelope, signer, signature)
				}

				project := e.fields(state{N: "projects", R: "projects", Page: e.entityIndex("build", "project", i), At: at.Unix()})
				build, stage, artifact := get("pipelines", "builds"), get("pipelines", "stages"), get("pipelines", "artifacts")
				rollout, revision := get("deployments", "rollouts"), get("deployments", "revisions")
				ordered(project["created_at"], build["committed_at"], build["created_at"], stage["created_at"], stage[stage["status"]+"_at"], build[build["status"]+"_at"], artifact["created_at"], rollout["created_at"], revision["created_at"])

				if build["trigger"] != stage["trigger"] || build["trigger"] != artifact["trigger"] || build["status"] != stage["status"] || (revision["status"] == "released") != (rollout["status"] == "deployed") {
					t.Fatal(build, stage, artifact, rollout, revision)
				}
			}
		}
	}
}

func TestEmploymentTimeline(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, rate := range []float64{0, 1} {
		org := Organization{Established: "2023-01-01", Holidays: []string{"2023-01-02"}}
		org.Workforce.TurnoverRate = &rate
		e := engine(t, WithOrganization(org), WithReferenceTime(at), WithOrganizationSeed("demo"))

		for i := range uint64(32) {
			employee := func(when time.Time) map[string]string {
				return e.fields(state{N: "hr", R: "employees", Page: i, At: when.Unix()})
			}

			v := employee(at)
			if e.employeeRole(i) != "member" {
				if v["created_at"] != "2023-01-03T08:00:00Z" || v["status"] != "employed" {
					t.Fatal(v)
				}

				continue
			}

			if rate == 0 {
				if v["status"] == "terminated" || v["terminated_at"] != "" {
					t.Fatal(v)
				}

				continue
			}

			end, err := time.Parse(time.RFC3339, v["terminated_at"])
			if err != nil || employee(end.Add(-time.Second))["status"] == "terminated" || employee(end)["terminated_at"] != v["terminated_at"] || employee(at.AddDate(1, 0, 0))["terminated_at"] != v["terminated_at"] {
				t.Fatal(err, v)
			}
		}
	}
}
