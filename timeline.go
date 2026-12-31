package utgard

import (
	"slices"
	"time"
)

// Related events use a common business date with ordered offsets.
func (e *Engine) creation(s state, entity string, i uint64) time.Time {
	group := entity
	offset := time.Duration(0)

	switch entity {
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
	// The historical baseline never moves when the observation clock advances.
	day := e.established.AddDate(0, 0, int(x%730))
	if s.Day != 0 {
		day = time.Unix(s.Day, 0).UTC()
	}

	day = day.In(e.zone)
	at := time.Date(day.Year(), day.Month(), day.Day(), 8+int(x>>12%8), int(x>>20%60), int(x>>32%60), 0, e.zone)

	cutoff := time.Unix(s.At, 0).Add(-3 * time.Hour)
	if at.After(cutoff) {
		at = at.AddDate(0, 0, -int(at.Sub(cutoff).Hours()/24)-1)
	}

	for !slices.Contains(e.org.Workdays, at.Weekday()) {
		at = at.AddDate(0, 0, -1)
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

	switch r.Entity {
	case "build", "pipelines_stages":
		f["status"] = "passed"
		elapsed = 15 * time.Minute
	case "deployments_rollouts":
		f["status"] = "deployed"
		elapsed = 10 * time.Minute

		if x%9 == 0 {
			f["status"] = "failed"
		}
	case "invoice":
		f["status"] = "issued"

		elapsed = 75 * time.Minute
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
		elapsed = 15 * time.Minute
	case "shipment", "fulfillment_deliveries", "shipments_tracking":
		f["status"] = "delivered"

		elapsed = 36 * time.Hour
		if age < elapsed {
			f["status"] = r.Fields["status"].Values[0]
			elapsed = time.Minute
		}
	case "employee":
		if age < 7*24*time.Hour {
			f["status"] = "onboarding"
		} else if f["status"] == "onboarding" {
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
