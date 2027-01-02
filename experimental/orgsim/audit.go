package orgsim

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/bpradana/utgard"
)

const (
	auditSamples = 8
	deepSamples  = 32
	// A seventh of the builds fails, so this many samples without a failure are not a coincidence.
	outcomeSamples = 256
)

// Finding is a contradiction that a visitor could notice.
type Finding struct {
	Code  string
	Kind  string
	Field string
}

// Report lists the findings of an audit. Each problem is listed once for each kind and field.
type Report struct {
	Kinds    int
	Findings []Finding
}

type auditor struct {
	source *Source
	now    time.Time
	shared map[string]any // The value of each entity, index and generator.
	report Report
}

// Audit checks a few records of every kind: references exist, kinds agree on shared values, and times are in order.
// Run it in a test after you change the organization or add a scenario.
func (s *Source) Audit() Report {
	checker := auditor{source: s, now: s.now(), shared: map[string]any{}, report: Report{}}

	for _, name := range s.Kinds() {
		checker.report.Kinds++

		for index := range min(auditSamples, s.count(name)) {
			checker.checkRecord(name, index)
		}

		checker.checkRecord(name, s.count(name)-1)
	}

	return checker.report
}

func (a *auditor) add(code, name, item string) {
	found := Finding{Code: code, Kind: name, Field: item}
	if !slices.Contains(a.report.Findings, found) {
		a.report.Findings = append(a.report.Findings, found)
	}
}

func (a *auditor) checkRecord(name string, index uint64) {
	values := a.source.values(name, index, a.now)
	if !reflect.DeepEqual(values, a.source.values(name, index, a.now)) {
		a.add("unstable", name, "")
	}

	a.checkValues(name, values)

	for key, item := range a.source.kinds[name].fields {
		if item.Generator == generatorEnum {
			continue // A status can differ by kind, and lifecycle rules change it.
		}

		slot := fmt.Sprint(item.Entity, "/", a.source.recordIndex(name, item.Entity, index), "/", item.Generator, item.Prefix)

		prior, seen := a.shared[slot]
		if seen && prior != values[key] {
			a.add("entity_conflict", name, key)
		}

		a.shared[slot] = values[key]
	}
}

func (a *auditor) checkValues(name string, values row) {
	if values["status"] == "archived" && values["archived_at"] == nil {
		a.add("missing_archive", name, "archived_at")
	}

	for _, key := range slices.Sorted(maps.Keys(values)) {
		a.checkValue(name, key, values[key], values.time("created_at"))
	}
}

func (a *auditor) checkValue(name, key string, value any, created time.Time) {
	switch typed := value.(type) {
	case utgard.Ref:
		if typed.Index >= a.source.count(typed.Kind) {
			a.add("dangling_reference", name, key)
		}
	case []any:
		for _, item := range typed {
			a.checkValue(name, key, item, created)
		}
	case time.Time:
		a.checkTime(name, key, typed, created)
	}
}

func (a *auditor) checkTime(name, key string, value, created time.Time) {
	if value.After(a.now) {
		a.add("future", name, key)
	}

	// A commit is the only event before the record itself.
	if key != "created_at" && !created.IsZero() && value.Before(created) != (key == "committed_at") {
		a.add("timeline", name, key)
	}
}

// DeepAudit adds checks of business facts across kinds, on five days of up to a year after the current time.
func (s *Source) DeepAudit() Report {
	checker := auditor{source: s, now: s.now(), shared: nil, report: s.Audit()}

	for _, name := range s.Kinds() {
		checker.checkHistory(name)
	}

	return checker.report
}

func (a *auditor) checkHistory(name string) {
	samples := min(deepSamples, a.source.count(name))
	titles := map[any]bool{}

	for index := range samples {
		first := a.source.values(name, index, a.now)
		titles[first["title"]] = true

		for _, days := range []int{0, 1, 7, 90, 365} {
			a.checkDay(name, index, a.now.AddDate(0, 0, days), first)
		}
	}

	if samples == deepSamples && len(titles) == 1 && !titles[nil] {
		a.add("constant_content", name, "title")
	}

	if name == entityBuild || name == entityRollout {
		a.checkOutcomes(name)
	}
}

func (a *auditor) checkOutcomes(name string) {
	if a.source.count(name) < outcomeSamples {
		return
	}

	first := a.source.values(name, 0, a.now)["status"]

	for index := range uint64(outcomeSamples) {
		if a.source.values(name, index, a.now)["status"] != first {
			return
		}
	}

	a.add("constant_outcome", name, "status")
}

func (a *auditor) checkDay(name string, index uint64, now time.Time, first row) {
	values := a.source.values(name, index, now)
	later := auditor{source: a.source, now: now, shared: nil, report: a.report}
	later.checkValues(name, values)
	a.report = later.report

	if !a.source.validCreation(values, first) {
		a.add("calendar", name, "created_at")
	}

	if !a.source.validBusiness(name, index, now, values) {
		a.add("business", name, "")
	}
}

func (s *Source) validCreation(values, first row) bool {
	created := values.time("created_at")

	return created.Equal(first.time("created_at")) &&
		(created.IsZero() || !created.Before(s.established) && s.workingDay(created.In(s.zone)))
}

// ordered reports whether all values are times and none is before the previous one.
func ordered(stamps ...any) bool {
	var previous time.Time

	for _, stamp := range stamps {
		at, ok := stamp.(time.Time)
		if !ok || at.Before(previous) {
			return false
		}

		previous = at
	}

	return true
}

// agree reports whether two records have the same value in every named field.
func agree(first, second row, names ...string) bool {
	return !slices.ContainsFunc(names, func(name string) bool { return first[name] != second[name] })
}

// view is a record with access to the records around it at the same time.
type view struct {
	source *Source
	entity string
	index  uint64
	now    time.Time
	values row
}

// related returns the record of another entity that belongs to this one.
func (v view) related(entity string) row {
	return v.source.values(entity, v.source.recordIndex(v.entity, entity, v.index), v.now)
}

// refers reports whether a field holds the reference that belongs in it.
func (v view) refers(name, entity string) bool {
	return v.values[name] == ref(entity, v.source.recordIndex(v.entity, entity, v.index))
}

// follows reports whether this record was not created before a related one.
func (v view) follows(entity string) bool {
	return ordered(v.related(entity)["created_at"], v.values["created_at"])
}

// validBusiness checks the facts that one record shares with others. A kind without a rule is always valid.
func (s *Source) validBusiness(entity string, index uint64, now time.Time, values row) bool {
	check, known := businessRules()[entity]

	return !known || check(view{source: s, entity: entity, index: index, now: now, values: values})
}

func businessRules() map[string]func(view) bool {
	return map[string]func(view) bool{
		entityEmployee:              view.validEmployee,
		entityReview:                view.validPersonnel,
		entityBenefit:               view.validPersonnel,
		entityInbox:                 view.validPersonnel,
		entityThread:                view.validThread,
		entityDraft:                 view.validDraft,
		"devices_devices":           view.validDevice,
		entityConversation:          view.validConversation,
		entityMessage:               view.validMessage,
		entityTicket:                view.validTicket,
		entityInvoice:               view.validInvoice,
		"reconciliation_statements": view.validReconciliation,
		"reconciliation_entries":    view.validReconciliation,
		"reconciliation_matches":    view.validReconciliation,
		entityDelivery:              view.validDelivery,
		entityBoard:                 view.validWorkspace,
		entityTask:                  view.validWorkspace,
		entityIssue:                 view.validProject,
		entityMilestone:             view.validProject,
		entityExport:                view.validExport,
		entityExportJob:             view.validExport,
		entityExportFile:            view.validExport,
		entityBuild:                 view.validBuild,
		entityRollout:               view.validRollout,
		entityRevision:              view.validRevision,
		entityEnvelope:              view.validEnvelope,
		entitySignature:             view.validSignature,
		"observability_alerts":      func(v view) bool { return v.refers("service_id", entityService) },
	}
}

func (v view) validEmployee() bool {
	return v.validTeam() && v.validManager()
}

func (v view) validTeam() bool {
	team := v.related(entityTeam)

	return v.refers("team_id", entityTeam) && team["status"] == statusActive && v.follows(entityTeam) &&
		agree(team, v.values, "department_id") && team.contains("members", ref(entityEmployee, v.index))
}

func (v view) validManager() bool {
	if v.index == 0 {
		return v.values["manager_id"] == nil
	}

	manager := v.source.manager(v.index)
	boss := v.source.values(entityEmployee, manager, v.now)

	return v.values["manager_id"] == ref(entityEmployee, manager) && boss["role"] != roleMember &&
		boss["status"] == statusEmployed
}

func (v view) validPersonnel() bool {
	employee := v.related(entityEmployee)
	if !v.refers("employee_id", entityEmployee) || !v.follows(entityEmployee) {
		return false
	}

	left := employee.time("terminated_at")
	if left.IsZero() {
		return true
	}

	if !v.values.time("created_at").Before(left) {
		return false
	}

	expected := map[string]string{
		entityReview: statusCompleted, entityInbox: statusDisabled, entityDraft: statusDraft,
	}[v.entity]

	return expected == "" || v.values["status"] == expected && v.values.time("completed_at").Before(left)
}

func (v view) validThread() bool {
	return v.validPersonnel() && v.follows(entityInbox) && v.values.contains("participants", v.values["employee_id"])
}

func (v view) validDraft() bool {
	return v.validPersonnel() && v.follows(entityThread)
}

func (v view) validDevice() bool {
	return v.refers("employee_id", entityEmployee) && agree(v.related(entityEmployee), v.values, "office")
}

func (v view) validConversation() bool {
	inbox := v.related(entityInbox)

	return inbox["conversation_id"] == ref(entityConversation, v.index) && agree(inbox, v.values, "employee_id") &&
		v.values.contains("participants", v.values["employee_id"])
}

func (v view) validMessage() bool {
	sender, conversation := v.related(entityEmployee), v.related(entityConversation)

	return v.refers("employee_id", entityEmployee) && v.refers("conversation_id", entityConversation) &&
		sender["display_name"] == v.values["sender"] && v.follows(entityEmployee) && v.follows(entityConversation) &&
		conversation.contains("participants", v.values["employee_id"]) &&
		v.sentBefore(conversation.time("archived_at")) && v.sentBefore(sender.time("terminated_at"))
}

// sentBefore accepts a zero time, which means that the conversation or the job goes on.
func (v view) sentBefore(end time.Time) bool {
	last := cmp.Or(v.values.time("sent_at"), v.values.time("created_at"))

	return end.IsZero() || !last.After(end)
}

func (v view) validTicket() bool {
	reply := v.related(entityReply)
	if reply["status"] != "sent" {
		return true
	}

	status := v.values.status()
	if status == "resolved" || status == "closed" {
		return ordered(v.values["created_at"], reply["sent_at"], v.values[status+"_at"])
	}

	return ordered(v.values["created_at"], reply["sent_at"])
}

func (v view) validInvoice() bool {
	order, receipt := v.related(entityOrder), v.related(entityReceipt)
	void := v.values["status"] == statusVoid

	return v.validTotal() && agree(receipt, v.values, "total", "currency") && agree(order, v.values, "customer_id") &&
		receipt["invoice_id"] == ref(entityInvoice, v.index) && void == (receipt["status"] == statusVoid) &&
		v.refers("order_id", entityOrder) && void == (order["status"] == statusCancelled) &&
		v.validPayment(receipt)
}

func (v view) validTotal() bool {
	item := v.related(entityInvoiceItem)
	price, priceOK := item["unit_price"].(int)
	quantity, quantityOK := item["quantity"].(int)

	return priceOK && quantityOK && price*quantity > 0 && v.values["total"] == price*quantity
}

// validPayment requires the payment before the receipt, except while the newest invoices are open.
func (v view) validPayment(receipt row) bool {
	if v.values["status"] != "paid" {
		return v.follows(entityOrder)
	}

	return v.follows(entityOrder) && ordered(v.values["created_at"], v.values["paid_at"], receipt["created_at"])
}

func (v view) validReconciliation() bool {
	invoice := v.related(entityInvoice)

	return v.refers("invoice_id", entityInvoice) && agree(invoice, v.values, "total", "payment_id") &&
		v.follows(entityInvoice) && !invoice.time("paid_at").After(v.values.time("created_at"))
}

func (v view) validDelivery() bool {
	return v.refers("parcel_id", entityParcel) && agree(v.related(entityParcel), v.values, "order_id") &&
		v.follows(entityParcel)
}

func (v view) validWorkspace() bool {
	return agree(v.related(entityWorkspace), v.values, "project_id", "repository_id") && v.follows(entityWorkspace)
}

func (v view) validProject() bool {
	return v.refers("project_id", entityProject) && agree(v.related(entityProject), v.values, "repository_id") &&
		agree(v.related(entityBuild), v.values, "project_id")
}

func (v view) validExport() bool {
	return v.refers("dataset_id", entityAnalytics) && v.follows(entityAnalytics)
}

func (v view) validBuild() bool {
	stage, artifact := v.related(entityStage), v.related(entityArtifact)
	build := ref(entityBuild, v.index)

	return v.refers("project_id", entityProject) && stage["build_id"] == build && artifact["build_id"] == build &&
		agree(stage, v.values, "trigger") && agree(artifact, v.values, "trigger") && v.validPipeline(stage, artifact)
}

func (v view) validPipeline(stage, artifact row) bool {
	project := v.related(entityProject)
	started := ordered(project["created_at"], v.values["committed_at"], v.values["created_at"], stage["created_at"])

	if project["status"] != statusActive || !started || v.values["status"] == statusRunning {
		return started && project["status"] == statusActive
	}

	finished := v.values.status() + "_at"

	return agree(stage, v.values, "status") &&
		ordered(stage["created_at"], stage[finished], v.values[finished], artifact["created_at"])
}

func (v view) validRollout() bool {
	build, project := v.related(entityBuild), v.related(entityProject)
	if !v.refers("build_id", entityBuild) || !agree(build, v.values, "project_id", "commit_id") ||
		!project.contains("repositories", v.values["repository_id"]) {
		return false
	}

	if build["status"] == statusFailed {
		return v.values["status"] == statusBlocked
	}

	return v.values["status"] != statusBlocked && ordered(build["passed_at"], v.values["created_at"])
}

func (v view) validRevision() bool {
	rollout := v.related(entityRollout)
	if !agree(rollout, v.values, "environment", "build_id") {
		return false
	}

	if rollout["status"] != statusDeployed {
		return v.values["status"] == statusStaged && v.values["released_at"] == nil
	}

	return v.values["status"] == statusReleased &&
		ordered(rollout["deployed_at"], v.values["created_at"], v.values["released_at"])
}

func (v view) validEnvelope() bool {
	signer, signature := v.related("esignature_signers"), v.related(entitySignature)
	if !agree(signer, v.values, "workflow", "document_id") || !agree(signature, v.values, "workflow", "document_id") {
		return false
	}

	if v.values["status"] != "signed" {
		return true
	}

	return ordered(v.values["created_at"], signer["created_at"], signature["created_at"], signer["signed_at"],
		signature["signed_at"], v.values["signed_at"])
}

func (v view) validSignature() bool {
	employee := v.source.recordIndex(v.entity, entityEmployee, v.index)
	if v.values["approver_id"] != v.source.managerRef(employee) {
		return false
	}

	return v.refers("document_id", entityDocument) && v.follows(entityDocument)
}
