package utgard

import (
	"slices"
	"strconv"
	"time"
)

// Each offset is measured in minutes from a shared business event.
var eventOffsets = map[string]struct {
	root    string
	minutes int
}{
	"documents_folders":         {"document", 0},
	"documents_revisions":       {"document", 10},
	"esignature_envelopes":      {"document", 20},
	"esignature_signers":        {"document", 25},
	"esignature_signatures":     {"document", 40},
	"invoice":                   {"order", 10},
	"invoicing_items":           {"order", 11},
	"parcel":                    {"order", 30},
	"shipment":                  {"order", 45},
	"shipments_tracking":        {"order", 50},
	"fulfillment_deliveries":    {"order", 60},
	"invoicing_receipts":        {"order", 90},
	"reconciliation_statements": {"order", 100},
	"reconciliation_entries":    {"order", 110},
	"reconciliation_matches":    {"order", 120},
	"pipelines_stages":          {"build", 1},
	"pipelines_artifacts":       {"build", 25},
	"deployments_rollouts":      {"build", 40},
	"deployments_revisions":     {"build", 60},
	"analytics_dimensions":      {"analytics_datasets", 2},
	"analytics_reports":         {"analytics_datasets", 5},
	"reporting_reports":         {"analytics_datasets", 15},
	"reporting_schedules":       {"analytics_datasets", 20},
	"reporting_runs":            {"analytics_datasets", 25},
	"exports_exports":           {"analytics_datasets", 30},
	"exports_jobs":              {"analytics_datasets", 31},
	"exports_files":             {"analytics_datasets", 35},
	"collaboration_boards":      {"collaboration_workspaces", 10},
	"collaboration_tasks":       {"collaboration_workspaces", 15},
	"support_tickets":           {"support_queues", 10},
	"support_replies":           {"support_queues", 20},
}

func (e *Engine) workingDay(day time.Time) bool {
	return slices.Contains(e.org.Workdays, day.Weekday()) && !e.holidays[day.Format(time.DateOnly)]
}

// Walk local calendar dates, including across DST changes.
func (e *Engine) older(s state) (state, bool) {
	entity := e.catalog[s.N].Spec.Resources[s.R].Entity
	if entity == "" || persistentEntity(entity) {
		return s, false
	}

	day := time.Unix(s.At, 0).In(e.zone)

	s.Edge = "recent"
	if s.Day != 0 {
		day = time.Unix(s.Day, 0).In(e.zone)
		s.Edge = "previous_day"
	}

	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, e.zone).AddDate(0, 0, -1)
	for !day.Before(e.established) {
		end := time.Date(day.Year(), day.Month(), day.Day(), e.org.EndHour, 0, 0, 0, e.zone)
		if e.workingDay(day) && day.Unix() != 0 && end.Add(3*time.Hour).Unix() <= s.At {
			s.Day = day.Unix()
			if entity == "messaging_conversations" && e.org.Employees > 5 {
				// A new day opens another thread while preserving its participants on child links.
				s.Page += 1 + fieldSeed(e.daySeed(s), entity, 0, "thread")%uint64((e.org.Employees-1)/5)
			}

			return s, true
		}

		day = day.AddDate(0, 0, -1)
	}

	return s, false
}

// Related events use a common business date with ordered offsets.
func (e *Engine) creation(s state, entity string, i uint64) time.Time {
	if persistentEntity(entity) {
		s.Day = 0
	}

	group := entity
	offset := time.Duration(0)

	if event, ok := eventOffsets[entity]; ok {
		group = event.root
		offset = time.Duration(event.minutes) * time.Minute
	}

	switch entity {
	case "messaging_messages", "messaging_attachments":
		group = "messaging_conversations"
		offset = time.Duration(i%5+1) * time.Minute
		i /= 5
	case "department", "organization":
		s.Day = 0
	}

	x := fieldSeed(e.daySeed(s), group, i, "created_at")
	// Related steps share the same variation to preserve their order.
	offset += offset * time.Duration(x%25) / 100
	// The historical baseline never moves when the observation clock advances.
	days := int(x % 730)
	if entity == "employee" {
		days = int(x % 45)
		if i%6 == 0 {
			days = 0
		}
	}

	if group == "document" || group == "order" || group == "build" {
		days += 60
		if group == "order" && x%4 == 0 {
			// Seasonal sales concentrate part of the volume near the year end.
			days = 300 + int(x>>16%60) + 365*int(x>>22%2)
		}
	}

	day := e.established.AddDate(0, 0, days)
	if s.Day != 0 {
		day = time.Unix(s.Day, 0).UTC()
	}

	day = day.In(e.zone)
	at := time.Date(day.Year(), day.Month(), day.Day(), e.org.StartHour+int((x>>12)%65536)%(e.org.EndHour-e.org.StartHour), int(x>>20%60), int(x>>32%60), 0, e.zone)

	// Anchor historical records to the date the world was initialized.
	cutoff := min(s.At, e.reference.Unix())
	if s.Day != 0 {
		cutoff = s.At
	}

	latest := time.Unix(cutoff, 0).Add(-3 * time.Hour)
	if at.After(latest) {
		at = at.AddDate(0, 0, -int(at.Sub(latest).Hours()/24)-1)
	}

	for !e.workingDay(at) {
		at = at.AddDate(0, 0, -1)
	}

	for at.Before(e.established) || !e.workingDay(at) {
		at = at.AddDate(0, 0, 1)
	}

	return at.Add(offset).UTC()
}

func (e *Engine) daySeed(s state) string {
	if s.Day == 0 {
		return e.worldSeed
	}

	return e.worldSeed + "/" + strconv.FormatInt(s.Day, 10)
}

func (e *Engine) lifecycle(s state, r Resource, f map[string]string) {
	created, err := time.Parse(time.RFC3339, f["created_at"])
	if err != nil || len(r.Fields["status"].Values) == 0 {
		return
	}

	age := time.Unix(s.At, 0).Sub(created)
	seed := e.daySeed(s)
	x := fieldSeed(seed, r.Entity, s.Page, "elapsed")

	elapsed := time.Duration(1+x%480) * time.Hour
	if s.Day != 0 {
		elapsed = time.Duration(1+x%90) * time.Minute
	}

	cancelled := fieldSeed(seed, "order", s.Page, "cancelled")%11 == 0
	if cancelled {
		switch r.Entity {
		case "order", "parcel", "shipment", "fulfillment_deliveries", "shipments_tracking":
			f["status"] = "cancelled"
			f["cancelled_at"] = created.Add(time.Minute).Format(time.RFC3339)

			return
		case "invoice", "invoicing_receipts":
			f["status"] = "void"
			return
		case "invoicing_items":
			f["status"] = "credited"
			return
		}
	}

	buildFailed := fieldSeed(seed, "build", s.Page, "outcome")%7 == 0

	switch r.Entity {
	case "messaging_messages":
		elapsed = time.Duration(1+x%15) * time.Minute
	case "messaging_conversations":
		elapsed = time.Duration(30+x%120) * time.Minute
	case "collaboration_workspaces":
		elapsed = time.Duration(30+x%120) * time.Minute
	case "esignature_envelopes", "esignature_signers", "esignature_signatures":
		f["status"] = "signed"

		elapsed = time.Duration(5+x%65) * time.Minute
		if age < elapsed {
			f["status"] = r.Fields["status"].Values[0]
		}
	case "build", "pipelines_stages":
		f["status"] = "passed"
		if buildFailed {
			f["status"] = "failed"
		}

		elapsed = time.Duration(3+x%14) * time.Minute
	case "deployments_rollouts":
		f["status"] = "deployed"
		elapsed = 10 * time.Minute

		if buildFailed {
			f["status"] = "blocked"
		} else if x%9 == 0 {
			f["status"] = "failed"
		}
	case "invoice":
		f["status"] = "issued"

		elapsed = time.Duration(25+x%50) * time.Minute
		if age >= elapsed {
			f["status"] = "paid"
		}
	case "invoicing_receipts":
		f["status"] = "settled"
		elapsed = time.Minute
	case "order":
		f["status"] = "pending"

		elapsed = 48 * time.Hour
		if age >= elapsed {
			f["status"] = "fulfilled"
		}
	case "parcel":
		f["status"] = "dispatched"
		elapsed = time.Duration(3+x%14) * time.Minute
	case "shipment", "fulfillment_deliveries", "shipments_tracking":
		f["status"] = "delivered"

		elapsed = 36 * time.Hour
		if age < elapsed {
			f["status"] = r.Fields["status"].Values[0]
			elapsed = time.Minute
		}
	case "employee":
		switch {
		case s.Page%6 == 0:
			f["status"] = "employed"
		case age < 7*24*time.Hour:
			f["status"] = "onboarding"
		case f["status"] == "onboarding":
			f["status"] = "employed"
		}
	case "backups_backups":
		f["status"] = "running"

		elapsed = time.Duration(5+x%90) * time.Minute
		if age >= elapsed {
			f["status"] = "completed"
			if x%23 == 0 {
				f["status"] = "failed"
			}
		}
	}

	if status := f["status"]; slices.Contains(r.Dated, status) && age > 0 {
		f[status+"_at"] = created.Add(min(elapsed, age)).Format(time.RFC3339)
	}
}
