package utgard

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"
)

// DeepAudit projects historical records at five dates and checks business relationships.
func (e *Engine) DeepAudit() AuditReport {
	report := e.Audit()

	for _, name := range slices.Sorted(maps.Keys(e.enabled)) {
		for _, key := range slices.Sorted(maps.Keys(e.catalog[name].Spec.Resources)) {
			resource := e.catalog[name].Spec.Resources[key]
			e.auditHistory(name, key, resource, e.reporter(&report, name, key))
		}
	}

	return report
}

func (e *Engine) auditHistory(name, key string, resource Resource, issue reportIssue) {
	check := func(code, field, msg string) { issue(code, "error", field, msg) }
	pages := e.auditCount(resource.Entity, 32)
	statuses := map[string]bool{}
	titles := map[string]bool{}

	for i := range pages {
		s := state{N: name, R: key, Page: i, At: e.reference.Unix(), Seed: "audit"}
		first := e.values(s)

		const historySamples = 4
		if i < historySamples {
			e.auditOlder(s, resource, check)
		}

		statuses[fmt.Sprint(first["status"])] = true
		if title, ok := first["title"].(string); ok {
			titles[title] = true
		}

		e.auditFuture(s, resource, first, check)
	}

	if len(titles) == 1 {
		check("constant_content", "title", "All sampled titles are identical")
	}

	checkOutcomes(resource, statuses, check)
}

func checkOutcomes(resource Resource, statuses map[string]bool, check func(string, string, string)) {
	if (resource.Entity == entityBuild || resource.Entity == entityDeploymentsRollouts) && len(statuses) < 2 {
		check("constant_outcome", "status", "Expected multiple outcomes")
	}
}

func (e *Engine) auditOlder(s state, resource Resource, check func(string, string, string)) {
	older := s

	for range 2 {
		var ok bool

		older, ok = e.older(older)
		if !ok {
			break
		}

		if !e.validBusiness(older, resource.Entity, e.values(older)) {
			check("dated_"+resource.Entity, "", "Related business facts disagree on an earlier business day")
		}
	}
}

func (e *Engine) auditFuture(s state, resource Resource, first map[string]any, check func(string, string, string)) {
	for _, days := range []int{0, 1, 7, 90, 365} {
		s.At = e.reference.AddDate(0, 0, days).Unix()

		values := e.values(s)
		if !reflect.DeepEqual(values["id"], first["id"]) || !reflect.DeepEqual(values["created_at"], first["created_at"]) {
			check("historical_drift", "created_at", "Historical identity or creation changed")
		}

		if !e.validStamp(s, values["created_at"]) {
			check("calendar", "created_at", "Creation outside business calendar")
		}

		if !e.validBusiness(s, resource.Entity, values) {
			check("business_"+resource.Entity, "", "Related business facts disagree")
		}
	}
}

func (e *Engine) validStamp(s state, value any) bool {
	stamp, ok := value.(string)
	if !ok {
		return true
	}

	at, err := time.Parse(time.RFC3339, stamp)

	return err == nil && !at.Before(e.established) && at.Unix() <= s.At && e.workingDay(at.In(e.zone))
}

func (e *Engine) validBusiness(s state, entity string, values map[string]any) bool {
	if !e.validWorkflow(s, entity, values) {
		return false
	}

	row := businessRow{engine: e, view: s, fields: values}

	switch entity {
	case entityHRReviews, entityHRBenefits, entityEmailInboxes, entityEmailThreads, entityEmailDrafts:
		return row.validPersonnel(entity)
	case entityEmployee, "devices_devices", entityMessagingConversations, entityMessagingMessages:
		return row.validPeople(entity)
	case entityInvoice,
		"reconciliation_statements",
		"reconciliation_entries",
		"reconciliation_matches",
		entityFulfillmentDeliveries:
		return row.validBilling(entity)
	default:
		return row.validDelivery(entity)
	}
}

type businessRow struct {
	engine *Engine
	view   state
	fields map[string]any
}

func (row businessRow) lookup(pack, resource string, page uint64) map[string]any {
	target := row.view
	target.N, target.R, target.Page = pack, resource, page

	return row.engine.values(target)
}

func (row businessRow) validEmployment() bool {
	if row.view.Page >= uint64(max(1, row.engine.org.Employees)) {
		return true
	}

	team := row.lookup("organizations", "teams", row.engine.teamOf(row.view.Page))

	if !row.validTeam(team) {
		return false
	}

	return row.validManager()
}

func (row businessRow) validTeam(team map[string]any) bool {
	members, ok := team["members"].([]string)
	if !ok {
		return false
	}

	if team["status"] != statusActive ||
		!orderedTimes(team["created_at"], row.fields["created_at"]) ||
		team["id"] != row.fields["team_id"] ||
		team["department_id"] != row.fields["department_id"] ||
		!slices.Contains(members, fmt.Sprint(row.fields["id"])) {
		return false
	}

	return true
}

func (row businessRow) validManager() bool {
	if row.view.Page == 0 {
		return row.fields["manager_id"] == ""
	}

	boss := row.lookup("hr", "employees", row.engine.manager(row.view.Page))

	return boss["id"] == row.fields["manager_id"] && boss["role"] != roleMember && boss["status"] == statusEmployed
}

func (row businessRow) validDevice() bool {
	employee := row.lookup("hr", "employees", row.view.Page)

	return employee["office"] == row.fields["office"] && employee["id"] == row.fields["employee_id"]
}

func (row businessRow) validConversation() bool {
	inbox := row.lookup("email", "inboxes", row.view.Page)

	people, ok := row.fields["participants"].([]string)
	if !ok {
		return false
	}

	return inbox["conversation_id"] == row.fields["id"] &&
		inbox["employee_id"] == row.fields["employee_id"] &&
		slices.Contains(people, fmt.Sprint(inbox["employee_id"]))
}

func (row businessRow) validPersonnel(entity string) bool {
	employee := row.lookup("hr", "employees", row.view.Page)
	if employee["id"] != row.fields["employee_id"] || !orderedTimes(employee["created_at"], row.fields["created_at"]) {
		return false
	}

	if end, ok := employee["terminated_at"].(string); ok && !row.beforeDeparture(entity, end) {
		return false
	}

	switch entity {
	case entityEmailThreads:
		inbox := row.lookup("email", "inboxes", row.view.Page)

		return row.validThread() && orderedTimes(inbox["created_at"], row.fields["created_at"])
	case entityEmailDrafts:
		thread := row.lookup("email", "threads", row.view.Page)

		return orderedTimes(thread["created_at"], row.fields["created_at"])
	}

	return true
}

func (row businessRow) beforeDeparture(entity, end string) bool {
	if fmt.Sprint(row.fields["created_at"]) >= end {
		return false
	}

	switch entity {
	case entityHRReviews:
		return row.fields["status"] == statusCompleted &&
			orderedTimes(row.fields["created_at"], row.fields["completed_at"]) &&
			fmt.Sprint(row.fields["completed_at"]) < end
	case entityEmailInboxes:
		return row.fields["status"] == "disabled"
	case entityEmailDrafts:
		return row.fields["status"] == "draft"
	}

	return true
}

func (row businessRow) validThread() bool {
	people, ok := row.fields["participants"].([]string)
	if !ok {
		return false
	}

	return slices.Contains(people, fmt.Sprint(row.fields["employee_id"]))
}

func (row businessRow) validMessage() bool {
	sender := row.lookup("hr", "employees", row.engine.recordIndex(row.view, entityMessagingMessages, entityEmployee))
	if !row.validSender(sender) {
		return false
	}

	conversation := row.lookup(messagingScenario, "conversations", row.view.Page/5)

	people, ok := conversation["participants"].([]string)
	if !ok {
		return false
	}

	if conversation["archived_at"] != nil &&
		row.fields["sent_at"] != nil &&
		fmt.Sprint(row.fields["sent_at"]) > fmt.Sprint(conversation["archived_at"]) {
		return false
	}

	return conversation["id"] == row.fields["conversation_id"] &&
		slices.Contains(people, fmt.Sprint(row.fields["employee_id"])) &&
		fmt.Sprint(conversation["created_at"]) <= fmt.Sprint(row.fields["created_at"])
}

func (row businessRow) validPeople(entity string) bool {
	switch entity {
	case entityEmployee:
		return row.validEmployment()
	case "devices_devices":
		return row.validDevice()
	case entityMessagingConversations:
		return row.validConversation()
	case entityMessagingMessages:
		return row.validMessage()
	}

	return true
}

func (row businessRow) validReconciliation() bool {
	invoice := row.lookup("invoicing", "invoices", row.view.Page)

	return row.fields["invoice_id"] == invoice["id"] &&
		row.fields["total"] == invoice["total"] &&
		row.fields["payment_id"] == invoice["payment_id"] &&
		fmt.Sprint(row.fields["created_at"]) >= fmt.Sprint(invoice["created_at"]) &&
		(invoice["paid_at"] == nil ||
			fmt.Sprint(invoice["paid_at"]) <= fmt.Sprint(row.fields["created_at"]))
}

func (row businessRow) validInvoice() bool {
	item := row.lookup("invoicing", "items", row.view.Page)
	order := row.lookup("marketplace", "orders", row.view.Page)
	receipt := row.lookup("invoicing", "receipts", row.view.Page)

	return row.validAmount(item, receipt) && row.validReceipt(order, receipt) && row.validPayment(order, receipt)
}

func (row businessRow) validAmount(item, receipt map[string]any) bool {
	price, priceOK := item["unit_price"].(float64)
	qty, qtyOK := item["quantity"].(float64)

	if !priceOK || !qtyOK {
		return false
	}

	if price <= 0 ||
		qty <= 0 ||
		row.fields["total"] != price*qty ||
		row.fields["total"] != receipt["total"] ||
		row.fields["currency"] != receipt["currency"] {
		return false
	}

	return true
}

func (row businessRow) validReceipt(order, receipt map[string]any) bool {
	if (order["status"] == "cancelled") != (row.fields["status"] == statusVoid) ||
		(row.fields["status"] == statusVoid) != (receipt["status"] == statusVoid) {
		return false
	}

	if order["id"] != row.fields["order_id"] ||
		row.fields["customer_id"] != order["customer_id"] ||
		receipt["invoice_id"] != row.fields["id"] {
		return false
	}

	return true
}

func (row businessRow) validPayment(order, receipt map[string]any) bool {
	return fmt.Sprint(order["created_at"]) <= fmt.Sprint(row.fields["created_at"]) &&
		(row.fields["status"] == statusVoid ||
			row.fields["paid_at"] != nil &&
				fmt.Sprint(row.fields["paid_at"]) <= fmt.Sprint(receipt["created_at"]))
}

func (row businessRow) validParcel() bool {
	parcel := row.lookup("fulfillment", "parcels", row.view.Page)

	return parcel["id"] == row.fields["parcel_id"] &&
		parcel["order_id"] == row.fields["order_id"] &&
		fmt.Sprint(parcel["created_at"]) <= fmt.Sprint(row.fields["created_at"])
}

func (row businessRow) validBilling(entity string) bool {
	switch entity {
	case "reconciliation_statements", "reconciliation_entries", "reconciliation_matches":
		return row.validReconciliation()
	case entityInvoice:
		return row.validInvoice()
	case entityFulfillmentDeliveries:
		return row.validParcel()
	}

	return true
}

func (row businessRow) validWorkspace() bool {
	workspace := row.lookup("collaboration", "workspaces", row.view.Page)

	return row.fields["project_id"] == workspace["project_id"] &&
		row.fields["repository_id"] == workspace["repository_id"] &&
		fmt.Sprint(row.fields["created_at"]) >= fmt.Sprint(workspace["created_at"])
}

func (row businessRow) validProject() bool {
	project := row.lookup("projects", "projects", row.view.Page)
	build := row.lookup("pipelines", "builds", row.view.Page*8)

	return row.fields["project_id"] == project["id"] &&
		row.fields["repository_id"] == project["repository_id"] &&
		build["project_id"] == project["id"]
}

func (row businessRow) validExport() bool {
	dataset := row.lookup("analytics", "datasets", row.view.Page)

	return row.fields["dataset_id"] == dataset["id"] &&
		fmt.Sprint(dataset["created_at"]) <= fmt.Sprint(row.fields["created_at"])
}

func (row businessRow) validRollout() bool {
	build := row.lookup("pipelines", "builds", row.view.Page)
	project := row.lookup("projects", "projects", row.view.Page/8)

	repos, ok := project["repositories"].([]string)
	if !ok {
		return false
	}

	return validDeployment(textFields(build), row.fields) &&
		project["id"] == row.fields["project_id"] &&
		build["commit_id"] == row.fields["commit_id"] &&
		slices.Contains(repos, fmt.Sprint(row.fields["repository_id"]))
}

func (row businessRow) validSignature() bool {
	document := row.lookup("documents", "documents", row.view.Page)
	if row.view.Page%uint64(max(1, row.engine.org.Employees)) != 0 {
		approver := row.lookup("hr", "employees", row.engine.manager(row.view.Page%uint64(max(1, row.engine.org.Employees))))
		if approver["id"] != row.fields["approver_id"] ||
			approver["status"] != statusEmployed ||
			fmt.Sprint(approver["created_at"]) > fmt.Sprint(row.fields["created_at"]) {
			return false
		}
	}

	return document["id"] == row.fields["document_id"] &&
		fmt.Sprint(document["created_at"]) <= fmt.Sprint(row.fields["created_at"])
}

func (row businessRow) validAlert() bool {
	return row.lookup("infrastructure", "services", row.view.Page)["id"] == row.fields["service_id"]
}

func (row businessRow) validDelivery(entity string) bool {
	switch entity {
	case "collaboration_boards", "collaboration_tasks":
		return row.validWorkspace()
	case entityProjectsIssues, entityProjectsMilestones:
		return row.validProject()
	case entityExports, entityExportJobs, entityExportFiles:
		return row.validExport()
	case entityDeploymentsRollouts:
		return row.validRollout()
	case "esignature_signatures":
		return row.validSignature()
	case "observability_alerts":
		return row.validAlert()
	}

	return true
}

func (row businessRow) validSender(sender map[string]any) bool {
	if sender["id"] != row.fields["employee_id"] ||
		sender["display_name"] != row.fields["sender"] ||
		fmt.Sprint(sender["created_at"]) > fmt.Sprint(row.fields["created_at"]) ||
		sender["terminated_at"] != nil &&
			row.fields["sent_at"] != nil &&
			fmt.Sprint(row.fields["sent_at"]) >= fmt.Sprint(sender["terminated_at"]) {
		return false
	}

	return true
}
