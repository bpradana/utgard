package utgard

import (
	"encoding/json"
)

// entityIndex maps both directions of relationships with multiple children.
// One-to-one projections (including order, invoice and parcel) share an index.
func (e *Engine) entityIndex(from, to string, i uint64) uint64 {
	index := e.groupIndex(from, to, i)
	if count := e.businessCount(to); count > 0 {
		return index % count
	}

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

func (e *Engine) businessCount(entity string) uint64 {
	b := e.org.Business

	switch entity {
	case "customer":
		return nonnegative(b.Customers)
	case "supplier":
		return nonnegative(b.Suppliers)
	case "project":
		return nonnegative(b.ActiveProjects)
	case "repository":
		return nonnegative(b.ActiveProjects) * 2
	}

	return 0
}

func (e *Engine) groupIndex(from, to string, i uint64) uint64 {
	switch from {
	case "project", "projects_milestones", "projects_issues", "collaboration_workspaces", "collaboration_boards", "collaboration_tasks":
		switch to {
		case "organizations_teams":
			return e.teamOf(i % nonnegative(e.org.Employees))
		case "repository":
			return i * 2
		case "build":
			return i * 8
		}

	case "employee", "hr_reviews", "hr_benefits":
		if to == "employee" || to == "organizations_teams" || to == "department" {
			i %= uint64(max(1, e.org.Employees))
			if to != "employee" {
				return e.teamOf(i)
			}
		}
	case "organizations_teams":
		i %= e.teamCount()
		if to == "employee" {
			return e.teamStart(i)
		}
	}

	if from == "organization" {
		i = 0
	}

	if from == "department" {
		i %= uint64(len(e.org.Departments))
		if to == "employee" {
			return e.teamStart(i % e.teamCount())
		}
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
	if count := e.businessCount(e.catalog[s.N].Spec.Resources[s.R].Entity); count > 0 {
		return s.Page+1 < count
	}

	switch e.catalog[s.N].Spec.Resources[s.R].Entity {
	case "employee":
		return s.Page+1 < uint64(max(1, e.org.Employees))
	case "organizations_teams":
		return s.Page+1 < e.teamCount()
	}

	return true
}

func (e *Engine) teamCount() uint64 {
	return e.teamOf(nonnegative(e.org.Employees-1)) + 1
}
