package utgard

import (
	"encoding/json"
)

// entityIndex maps both directions of relationships with multiple children.
// One-to-one projections (including order, invoice and parcel) share an index.
func (e *Engine) entityIndex(from, to string, i uint64) uint64 {
	index := e.groupIndex(from, to, i)
	switch to {
	case "organization":
		return 0
	case "department":
		return index % uint64(len(e.org.Departments))
	case "organizations_teams":
		return index % e.teamCount()
	case "employee":
		return index % uint64(max(1, e.org.Employees))
	}

	return index
}

func (e *Engine) groupIndex(from, to string, i uint64) uint64 {
	switch from {
	case "project", "projects_milestones", "projects_issues", "collaboration_workspaces", "collaboration_boards", "collaboration_tasks":
		switch to {
		case "repository":
			return i * 2
		case "build":
			return i * 8
		}
	case "messaging_conversations":
		if to == "employee" {
			return i * 5
		}
	case "email_threads", "email_inboxes", "email_drafts":
		if to == "messaging_conversations" {
			return i / 5
		}
	case "employee", "hr_reviews", "hr_benefits":
		if to == "employee" || to == "organizations_teams" || to == "department" {
			i %= uint64(max(1, e.org.Employees))
		}
	case "organizations_teams":
		i %= e.teamCount()
	}

	if from == "organization" {
		i = 0
	}

	if from == "department" {
		i %= uint64(len(e.org.Departments))
	}

	if size := e.groups[from][to]; size != 0 {
		return i / size
	}

	if size := e.groups[to][from]; size != 0 {
		return i * size
	}

	return i
}

func (e *Engine) values(s state) map[string]any {
	fields := e.fields(s)
	out := make(map[string]any, len(fields))

	spec := e.catalog[s.N].Spec.Resources[s.R]
	for key, value := range fields {
		switch spec.Fields[key].Type {
		case "json", "number":
			var typed any
			if err := json.Unmarshal([]byte(value), &typed); err != nil {
				panic(err)
			}

			out[key] = typed
		default:
			out[key] = value
		}
	}

	e.businessFields(s, spec.Entity, out)

	return out
}

func textFields(fields map[string]any) map[string]string {
	out := make(map[string]string, len(fields))
	for key, value := range fields {
		if str, ok := value.(string); ok {
			out[key] = str
			continue
		}

		data, _ := json.Marshal(value)
		out[key] = string(data)
	}

	return out
}

func (e *Engine) hasNext(s state) bool {
	switch e.catalog[s.N].Spec.Resources[s.R].Entity {
	case "employee":
		return s.Page+1 < uint64(max(1, e.org.Employees))
	case "organizations_teams":
		return s.Page+1 < e.teamCount()
	}

	return true
}

func (e *Engine) teamCount() uint64 {
	return (uint64(max(1, e.org.Employees)) + 5) / 6
}
