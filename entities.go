package utgard

import "encoding/json"

const (
	repositoriesPerProject = 2
	buildsPerProject       = 8
)

// entityIndex maps both directions of relationships with multiple children.
// One-to-one projections (including order, invoice and parcel) share an index.
func (e *Engine) entityIndex(from, to string, page uint64) uint64 {
	index := e.groupIndex(from, to, page)
	if count := e.businessCount(to); count > 0 {
		return index % count
	}

	switch to {
	case entityOrganization:
		return 0
	case entityDepartment:
		return index % uint64(len(e.org.Departments))
	case entityOrganizationsTeams:
		return index % e.teamCount()
	case entityEmployee:
		return index % uint64(max(1, e.org.Employees))
	}

	return index
}

func (e *Engine) businessCount(entity string) uint64 {
	business := e.org.Business

	switch entity {
	case "customer":
		return nonnegative(business.Customers)
	case "supplier":
		return nonnegative(business.Suppliers)
	case entityProject:
		return nonnegative(business.ActiveProjects)
	case "repository":
		return nonnegative(business.ActiveProjects) * repositoriesPerProject
	}

	return 0
}

func (e *Engine) groupIndex(from, to string, page uint64) uint64 {
	switch from {
	case entityProject,
		entityProjectsMilestones,
		entityProjectsIssues,
		entityCollaborationWorkspaces,
		"collaboration_boards",
		"collaboration_tasks":
		return e.projectIndex(from, to, page)
	case entityEmployee, "hr_reviews", "hr_benefits":
		return e.staffIndex(from, to, page)
	default:
		return e.directoryIndex(from, to, page)
	}
}

func (e *Engine) projectIndex(from, to string, page uint64) uint64 {
	switch to {
	case entityOrganizationsTeams:
		return e.teamOf(page % nonnegative(e.org.Employees))
	case "repository":
		return page * repositoriesPerProject
	case entityBuild:
		return page * buildsPerProject
	}

	return e.groupedIndex(from, to, page)
}

func (e *Engine) staffIndex(from, to string, page uint64) uint64 {
	if to == entityEmployee || to == entityOrganizationsTeams || to == entityDepartment {
		page %= uint64(max(1, e.org.Employees))
		if to != entityEmployee {
			return e.teamOf(page)
		}
	}

	return e.groupedIndex(from, to, page)
}

func (e *Engine) directoryIndex(from, to string, page uint64) uint64 {
	if from == entityOrganizationsTeams {
		page %= e.teamCount()
		if to == entityEmployee {
			return e.teamStart(page)
		}
	}

	if from == entityOrganization {
		page = 0
	}

	if from == entityDepartment {
		page %= uint64(len(e.org.Departments))
		if to == entityEmployee {
			return e.teamStart(page % e.teamCount())
		}
	}

	return e.groupedIndex(from, to, page)
}

func (e *Engine) groupedIndex(from, to string, page uint64) uint64 {
	if size := e.groups[from][to]; size != 0 {
		return page / size
	}

	if size := e.groups[to][from]; size != 0 {
		return page * size
	}

	return page
}

func (e *Engine) values(s state) map[string]any {
	fields := e.fields(s)
	out := make(map[string]any, len(fields))

	spec := e.catalog[s.N].Spec.Resources[s.R]
	for key, value := range fields {
		switch spec.Fields[key].Type {
		case "json", "number":
			var typed any

			err := json.Unmarshal([]byte(value), &typed)
			if err != nil {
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

		data, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}

		out[key] = string(data)
	}

	return out
}

func (e *Engine) hasNext(s state) bool {
	if count := e.businessCount(e.catalog[s.N].Spec.Resources[s.R].Entity); count > 0 {
		return s.Page+1 < count
	}

	switch e.catalog[s.N].Spec.Resources[s.R].Entity {
	case entityEmployee:
		return s.Page+1 < uint64(max(1, e.org.Employees))
	case entityOrganizationsTeams:
		return s.Page+1 < e.teamCount()
	}

	return true
}

func (e *Engine) teamCount() uint64 {
	return e.teamOf(nonnegative(e.org.Employees-1)) + 1
}
