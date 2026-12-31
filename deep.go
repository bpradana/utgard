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
	reported := map[string]bool{}

	for _, name := range slices.Sorted(maps.Keys(e.enabled)) {
		for _, key := range slices.Sorted(maps.Keys(e.catalog[name].Spec.Resources)) {
			r := e.catalog[name].Spec.Resources[key]
			statuses := map[string]bool{}
			titles := map[string]bool{}
			check := func(code, field, msg string) {
				id := name + "." + key + "." + code
				if reported[id] {
					return
				}

				reported[id] = true

				report.Findings = append(report.Findings, Finding{Seed: e.previewSeed, Code: code, Severity: "error", Scenario: name, Resource: key, Field: field, Message: msg})
			}

			pages := uint64(32)
			if count := e.businessCount(r.Entity); count > 0 {
				pages = min(pages, count)
			}

			for i := range pages {
				s := state{N: name, R: key, Page: i, At: e.reference.Unix(), Seed: "audit"}
				first := e.values(s)

				if i < 4 {
					older := s

					for range 2 {
						var ok bool

						older, ok = e.older(older)
						if !ok {
							break
						}

						if !e.validBusiness(older, r.Entity, e.values(older)) {
							check("dated_"+r.Entity, "", "Related business facts disagree on an earlier business day")
						}
					}
				}

				statuses[fmt.Sprint(first["status"])] = true
				if title, ok := first["title"].(string); ok {
					titles[title] = true
				}

				for _, days := range []int{0, 1, 7, 90, 365} {
					s.At = e.reference.AddDate(0, 0, days).Unix()

					v := e.values(s)
					if !reflect.DeepEqual(v["id"], first["id"]) || !reflect.DeepEqual(v["created_at"], first["created_at"]) {
						check("historical_drift", "created_at", "Historical identity or creation changed")
					}

					if stamp, ok := v["created_at"].(string); ok {
						at, err := time.Parse(time.RFC3339, stamp)

						local := at.In(e.zone)
						if err != nil || at.Before(e.established) || at.Unix() > s.At || !slices.Contains(e.org.Workdays, local.Weekday()) || e.holidays[local.Format(time.DateOnly)] {
							check("calendar", "created_at", "Creation outside business calendar")
						}
					}

					if !e.validBusiness(s, r.Entity, v) {
						check("business_"+r.Entity, "", "Related business facts disagree")
					}
				}
			}

			if len(titles) == 1 {
				check("constant_content", "title", "All sampled titles are identical")
			}

			if (r.Entity == "build" || r.Entity == "deployments_rollouts") && len(statuses) < 2 {
				check("constant_outcome", "status", "Expected multiple outcomes")
			}
		}
	}

	return report
}

func (e *Engine) validBusiness(s state, entity string, v map[string]any) bool {
	lookup := func(n, k string, i uint64) map[string]any {
		target := s
		target.N = n
		target.R = k
		target.Page = i

		return e.values(target)
	}
	i := s.Page

	if !e.validWorkflow(s, entity, v) {
		return false
	}

	switch entity {
	case "employee":
		if i >= uint64(max(1, e.org.Employees)) {
			return true
		}

		team := lookup("organizations", "teams", e.teamOf(i))

		members, _ := team["members"].([]string)
		if team["status"] != "active" || !orderedTimes(team["created_at"], v["created_at"]) || team["id"] != v["team_id"] || team["department_id"] != v["department_id"] || !slices.Contains(members, fmt.Sprint(v["id"])) {
			return false
		}

		if i == 0 {
			return v["manager_id"] == ""
		}

		boss := lookup("hr", "employees", e.manager(i))

		return boss["id"] == v["manager_id"] && boss["role"] != "member" && boss["status"] == "employed"
	case "devices_devices":
		employee := lookup("hr", "employees", i)
		return employee["office"] == v["office"] && employee["id"] == v["employee_id"]
	case "messaging_conversations":
		inbox := lookup("email", "inboxes", i)
		people, _ := v["participants"].([]string)

		return inbox["conversation_id"] == v["id"] && inbox["employee_id"] == v["employee_id"] && slices.Contains(people, fmt.Sprint(inbox["employee_id"]))
	case "email_threads":
		people, _ := v["participants"].([]string)
		return slices.Contains(people, fmt.Sprint(v["employee_id"]))
	case "collaboration_boards", "collaboration_tasks":
		workspace := lookup("collaboration", "workspaces", i)
		return v["project_id"] == workspace["project_id"] && v["repository_id"] == workspace["repository_id"] && fmt.Sprint(v["created_at"]) >= fmt.Sprint(workspace["created_at"])
	case "projects_issues", "projects_milestones":
		project := lookup("projects", "projects", i)
		build := lookup("pipelines", "builds", i*8)

		return v["project_id"] == project["id"] && v["repository_id"] == project["repository_id"] && build["project_id"] == project["id"]
	case "reconciliation_statements", "reconciliation_entries", "reconciliation_matches":
		invoice := lookup("invoicing", "invoices", i)
		return v["invoice_id"] == invoice["id"] && v["total"] == invoice["total"] && v["payment_id"] == invoice["payment_id"] && fmt.Sprint(v["created_at"]) >= fmt.Sprint(invoice["created_at"]) && (invoice["paid_at"] == nil || fmt.Sprint(invoice["paid_at"]) <= fmt.Sprint(v["created_at"]))
	case "exports_exports", "exports_jobs", "exports_files":
		dataset := lookup("analytics", "datasets", i)
		return v["dataset_id"] == dataset["id"] && fmt.Sprint(dataset["created_at"]) <= fmt.Sprint(v["created_at"])
	case "invoice":
		item := lookup("invoicing", "items", i)
		order := lookup("marketplace", "orders", i)
		receipt := lookup("invoicing", "receipts", i)
		price, _ := item["unit_price"].(float64)
		qty, _ := item["quantity"].(float64)

		if price <= 0 || qty <= 0 || v["total"] != price*qty || v["total"] != receipt["total"] || v["currency"] != receipt["currency"] {
			return false
		}

		if (order["status"] == "cancelled") != (v["status"] == "void") || (v["status"] == "void") != (receipt["status"] == "void") {
			return false
		}

		if order["id"] != v["order_id"] || v["customer_id"] != order["customer_id"] || receipt["invoice_id"] != v["id"] {
			return false
		}

		return fmt.Sprint(order["created_at"]) <= fmt.Sprint(v["created_at"]) && (v["status"] == "void" || v["paid_at"] != nil && fmt.Sprint(v["paid_at"]) <= fmt.Sprint(receipt["created_at"]))
	case "deployments_rollouts":
		build := lookup("pipelines", "builds", i)
		project := lookup("projects", "projects", i/8)
		repos, _ := project["repositories"].([]string)

		return validDeployment(textFields(build), v) && project["id"] == v["project_id"] && build["commit_id"] == v["commit_id"] && slices.Contains(repos, fmt.Sprint(v["repository_id"]))
	case "messaging_messages":
		sender := lookup("hr", "employees", e.recordIndex(s, entity, "employee"))
		if sender["id"] != v["employee_id"] || sender["display_name"] != v["sender"] || fmt.Sprint(sender["created_at"]) > fmt.Sprint(v["created_at"]) || sender["terminated_at"] != nil && v["sent_at"] != nil && fmt.Sprint(v["sent_at"]) >= fmt.Sprint(sender["terminated_at"]) {
			return false
		}

		conversation := lookup("messaging", "conversations", i/5)
		people, _ := conversation["participants"].([]string)

		if conversation["archived_at"] != nil && v["sent_at"] != nil && fmt.Sprint(v["sent_at"]) > fmt.Sprint(conversation["archived_at"]) {
			return false
		}

		return conversation["id"] == v["conversation_id"] && slices.Contains(people, fmt.Sprint(v["employee_id"])) && fmt.Sprint(conversation["created_at"]) <= fmt.Sprint(v["created_at"])
	case "fulfillment_deliveries":
		parcel := lookup("fulfillment", "parcels", i)
		return parcel["id"] == v["parcel_id"] && parcel["order_id"] == v["order_id"] && fmt.Sprint(parcel["created_at"]) <= fmt.Sprint(v["created_at"])
	case "esignature_signatures":
		document := lookup("documents", "documents", i)
		if i%uint64(max(1, e.org.Employees)) != 0 {
			approver := lookup("hr", "employees", e.manager(i%uint64(max(1, e.org.Employees))))
			if approver["id"] != v["approver_id"] || approver["status"] != "employed" || fmt.Sprint(approver["created_at"]) > fmt.Sprint(v["created_at"]) {
				return false
			}
		}

		return document["id"] == v["document_id"] && fmt.Sprint(document["created_at"]) <= fmt.Sprint(v["created_at"])
	case "observability_alerts":
		return lookup("infrastructure", "services", i)["id"] == v["service_id"]
	}

	return true
}
