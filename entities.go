package utgard

import (
	"encoding/json"
)

// entityIndex maps both directions of relationships with multiple children.
// One-to-one projections (including order, invoice and parcel) share an index.
func (e *Engine) entityIndex(from, to string, i uint64) uint64 {
	index := e.groupIndex(from, to, i)
	if to == "employee" {
		return index % uint64(max(1, e.org.Employees))
	}

	return index
}

func (e *Engine) groupIndex(from, to string, i uint64) uint64 {
	if from == "project" && to == "repository" {
		return i * 2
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
