package orgsim

import (
	"reflect"
	"testing"
	"time"
)

func TestWorkflowsAreOrdered(t *testing.T) {
	t.Parallel()

	for _, established := range []string{"2023-01-01", "2025-12-31"} {
		source := newSource(t, Config{Organization: Organization{Established: established}})

		for index := range uint64(96) {
			checkSignature(t, source, index)
			checkBuild(t, source, index)
			checkInvoice(t, source, index)
			checkExport(t, source, index)
		}
	}
}

func checkSignature(t *testing.T, source *Source, index uint64) {
	t.Helper()

	envelope := at(t, source, entityEnvelope, index)
	signer := at(t, source, "esignature_signers", index)
	signature := at(t, source, entitySignature, index)

	if signer["workflow"] != envelope["workflow"] || signature["workflow"] != envelope["workflow"] {
		t.Errorf("envelope %d: %v, %v, %v", index, envelope, signer, signature)
	}

	// The newest envelopes are not signed yet.
	if envelope["signed_at"] == nil {
		return
	}

	checkOrder(t, source, envelope["created_at"], signer["created_at"], signature["created_at"], signer["signed_at"],
		signature["signed_at"], envelope["signed_at"])
}

func checkBuild(t *testing.T, source *Source, index uint64) {
	t.Helper()

	build := at(t, source, entityBuild, index)
	project := at(t, source, entityProject, source.entityIndex(entityBuild, entityProject, index))
	stage := at(t, source, entityStage, index)
	artifact := at(t, source, entityArtifact, index)
	rollout := at(t, source, entityRollout, index)
	revision := at(t, source, entityRevision, index)

	checkOrder(t, source, project["created_at"], build["committed_at"], build["created_at"], stage["created_at"],
		stage[stage.status()+"_at"], build[build.status()+"_at"], artifact["created_at"],
		rollout["created_at"], revision["created_at"])

	if build["trigger"] != stage["trigger"] || build["trigger"] != artifact["trigger"] ||
		build["status"] != stage["status"] ||
		(revision["status"] == "released") != (rollout["status"] == "deployed") {
		t.Errorf("build %d: %v, %v, %v, %v, %v", index, build, stage, artifact, rollout, revision)
	}
}

func checkInvoice(t *testing.T, source *Source, index uint64) {
	t.Helper()

	invoice := at(t, source, entityInvoice, index)
	receipt := at(t, source, entityReceipt, index)

	if receipt["invoice_id"] != ref(entityInvoice, index) || receipt["total"] != invoice["total"] {
		t.Errorf("invoice %d: %v, %v", index, invoice, receipt)
	}

	stamps := []any{at(t, source, entityOrder, index)["created_at"], invoice["created_at"], receipt["created_at"]}
	if invoice["paid_at"] != nil {
		stamps = []any{stamps[0], stamps[1], invoice["paid_at"], stamps[2]}
	}

	checkOrder(t, source, stamps...)
}

func checkExport(t *testing.T, source *Source, index uint64) {
	t.Helper()

	file := at(t, source, entityExportFile, index)

	for _, entity := range []string{entityExport, entityExportJob} {
		export := at(t, source, entity, index)
		if export["format"] != file["format"] || export["completed_at"] != file["created_at"] ||
			export["dataset_id"] != file["dataset_id"] {
			t.Errorf("%s %d: %v, %v", entity, index, export, file)
		}
	}
}

func checkOrder(t *testing.T, source *Source, stamps ...any) {
	t.Helper()

	last, ok := stamps[len(stamps)-1].(time.Time)
	if !ok || !ordered(stamps...) || last.After(source.now()) {
		t.Errorf("unordered times %v", stamps)
	}
}

func TestEmployment(t *testing.T) {
	t.Parallel()

	for _, rate := range []float64{0, 1} {
		now := testReference().AddDate(5, 0, 0)
		source := newSource(t, Config{
			Organization: Organization{
				Established: "2023-01-01", Holidays: []string{"2023-01-02"}, Workforce: Workforce{TurnoverRate: &rate},
			},
			Now: func() time.Time { return now },
		})

		for index := range uint64(32) {
			checkEmployment(t, source, index, rate == 1 && source.employeeRole(index) == roleMember)
		}
	}
}

func checkEmployment(t *testing.T, source *Source, index uint64, left bool) {
	t.Helper()

	employee := at(t, source, entityEmployee, index)
	if (employee["status"] == statusTerminated) != left || (employee["terminated_at"] != nil) != left {
		t.Fatalf("employee %d left: %v, got %v", index, left, employee)
	}

	if left {
		checkDeparture(t, source, index, employee)
	}
}

func checkDeparture(t *testing.T, source *Source, index uint64, employee row) {
	t.Helper()

	end := employee.time("terminated_at")
	before := source.values(entityEmployee, index, end.Add(-time.Second))
	after := source.values(entityEmployee, index, end)

	if before["status"] == statusTerminated || !reflect.DeepEqual(after["terminated_at"], employee["terminated_at"]) {
		t.Errorf("departure at %v: before %v, after %v", end, before, after)
	}

	for _, entity := range []string{entityReview, entityBenefit, entityInbox, entityThread, entityDraft} {
		if item := at(t, source, entity, index); !item.time("created_at").Before(end) {
			t.Errorf("%s was created after the employee left: %v", entity, item)
		}
	}
}

func TestBusinessCalendar(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{
		Organization: Organization{Timezone: "Asia/Jakarta", Workdays: []time.Weekday{time.Wednesday}},
		Reference:    time.Date(2032, 6, 18, 0, 0, 0, 0, time.UTC),
	})

	newest := time.Time{}

	for index := range source.count(entityOrder) {
		created := at(t, source, entityOrder, index).time("created_at")
		if created.In(source.zone).Weekday() != time.Wednesday {
			t.Fatalf("order %d was created at %v", index, created)
		}

		if created.After(newest) {
			newest = created
		}
	}

	if age := source.reference.Sub(newest); age < 0 || age > 30*24*time.Hour {
		t.Errorf("the newest order is %v old", age)
	}

	assertClean(t, source.DeepAudit(), 90)
}

// A company that works until midnight could start a chain of events too late on the last day.
func TestNothingIsCreatedAfterTheReference(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{Organization: Organization{StartHour: 20, EndHour: 24}})

	for index := range source.count(entityOrder) {
		for _, entity := range []string{entityOrder, "reconciliation_matches"} {
			if created := source.creation(entity, index); created.After(source.reference) {
				t.Fatalf("%s %d was created at %v", entity, index, created)
			}
		}
	}
}

// The audit is only useful when it notices broken records.
func TestAuditFindsContradictions(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{})

	for entity, field := range map[string]string{
		entityEmployee:         "team_id",
		"devices_devices":      "office",
		entityInvoice:          "total",
		entityRollout:          "project_id",
		entityMessage:          "conversation_id",
		entityDelivery:         "order_id",
		entitySignature:        "document_id",
		"observability_alerts": "service_id",
		entityThread:           "employee_id",
		entityBuild:            "trigger",
		entityRevision:         "environment",
		entityEnvelope:         "workflow",
	} {
		values := at(t, source, entity, 13)
		if !source.validBusiness(entity, 13, source.now(), values) {
			t.Errorf("a correct %s was rejected: %v", entity, values)
		}

		values[field] = wrong
		if source.validBusiness(entity, 13, source.now(), values) {
			t.Errorf("a wrong %s.%s was accepted", entity, field)
		}
	}
}

func TestAuditReportsBadRecords(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{})
	created := testReference().AddDate(0, 0, -10)

	for code, values := range map[string]row{
		"dangling_reference": {"order_id": ref(entityOrder, source.count(entityOrder))},
		"timeline":           {"created_at": created, "closed_at": created.Add(-time.Hour)},
		"future":             {"created_at": testReference().Add(time.Hour)},
		"missing_archive":    {"created_at": created, "status": "archived"},
	} {
		checker := auditor{source: source, now: source.now(), shared: nil, report: Report{}}
		checker.checkValues("test", values)

		if len(checker.report.Findings) != 1 || checker.report.Findings[0].Code != code {
			t.Errorf("%s: unexpected findings %+v", code, checker.report.Findings)
		}
	}
}
