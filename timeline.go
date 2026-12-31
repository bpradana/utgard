package utgard

import (
	"slices"
	"time"
)

// Related events use a common business date with ordered offsets.
func (e *Engine) creation(s state, entity string, i uint64) time.Time {
	if persistentEntity(entity) {
		s.Day = 0
	}

	group := entity
	offset := time.Duration(0)

	switch entity {
	case "document", "documents_revisions", "esignature_envelopes", "esignature_signers", "esignature_signatures":
		group = "document"
		offset = map[string]time.Duration{"documents_revisions": 10, "esignature_envelopes": 20, "esignature_signers": 25, "esignature_signatures": 40}[entity] * time.Minute
	case "order", "invoice", "invoicing_items", "parcel", "shipment", "fulfillment_deliveries", "invoicing_receipts":
		group = "order"
		offset = map[string]time.Duration{"invoice": 10, "invoicing_items": 11, "parcel": 30, "shipment": 45, "fulfillment_deliveries": 60, "invoicing_receipts": 90}[entity] * time.Minute
	case "build", "pipelines_stages", "pipelines_artifacts", "deployments_rollouts", "deployments_revisions":
		group = "build"
		offset = map[string]time.Duration{"pipelines_stages": 1, "pipelines_artifacts": 25, "deployments_rollouts": 40, "deployments_revisions": 60}[entity] * time.Minute
	case "messaging_messages", "messaging_attachments":
		group = "messaging_conversations"
		offset = time.Duration(i%5+1) * time.Minute
		i /= 5
	case "department", "organization":
		s.Day = 0
	}

	x := fieldSeed(e.worldSeed, group, i, "created_at")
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

	cutoff := time.Unix(s.At, 0).Add(-3 * time.Hour)
	if at.After(cutoff) {
		at = at.AddDate(0, 0, -int(at.Sub(cutoff).Hours()/24)-1)
	}

	for !slices.Contains(e.org.Workdays, at.Weekday()) || e.holidays[at.Format(time.DateOnly)] {
		at = at.AddDate(0, 0, -1)
	}

	for at.Before(e.established) || !slices.Contains(e.org.Workdays, at.Weekday()) || e.holidays[at.Format(time.DateOnly)] {
		at = at.AddDate(0, 0, 1)
	}

	return at.Add(offset).UTC()
}

func (e *Engine) lifecycle(s state, r Resource, f map[string]string) {
	created, err := time.Parse(time.RFC3339, f["created_at"])
	if err != nil || len(r.Fields["status"].Values) == 0 {
		return
	}

	age := time.Unix(s.At, 0).Sub(created)
	x := fieldSeed(e.worldSeed, r.Entity, s.Page, "elapsed")

	elapsed := time.Duration(1+x%480) * time.Hour
	if s.Day != 0 {
		elapsed = time.Duration(1+x%90) * time.Minute
	}

	cancelled := fieldSeed(e.worldSeed, "order", s.Page, "cancelled")%11 == 0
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

	buildFailed := fieldSeed(e.worldSeed, "build", s.Page, "outcome")%7 == 0

	switch r.Entity {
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
