package utgard

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Finding describes a reproducible issue without exposing synthetic credentials.
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Scenario string `json:"scenario"`
	Resource string `json:"resource"`
	Field    string `json:"field"`
	Message  string `json:"message"`
}

// AuditReport covers the selected graph.
type AuditReport struct {
	Scenarios int       `json:"scenarios"`
	Resources int       `json:"resources"`
	Findings  []Finding `json:"findings"`
}

var uuidPattern = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

// Audit samples the compiled graph without invoking middleware, recording activity or issuing tokens.
func (e *Engine) Audit() AuditReport {
	report := AuditReport{Scenarios: len(e.names), Findings: []Finding{}}
	shared := map[string]string{}
	ids := map[string]string{}

	for _, name := range e.names {
		spec := e.catalog[name].Spec
		reachable := map[string]bool{}

		var visit func(string)

		visit = func(k string) {
			if reachable[k] {
				return
			}

			reachable[k] = true
			for _, rel := range spec.Resources[k].Relations {
				visit(rel.Resource)
			}
		}
		visit(spec.Entry)

		for _, k := range slices.Sorted(maps.Keys(spec.Resources)) {
			report.Resources++
			seen := map[string]bool{}
			issue := func(code, level, field, msg string) {
				if seen[code+"/"+field] {
					return
				}

				seen[code+"/"+field] = true
				report.Findings = append(report.Findings, Finding{code, level, name, k, field, msg})
			}

			r := spec.Resources[k]
			if !reachable[k] {
				issue("unreachable", "warning", "", "Add a relation from the entry graph")
			}

			if slices.Equal(r.Fields["status"].Values, []string{"active", "pending", "archived"}) {
				issue("generic_status", "warning", "status", "Choose states specific to the resource")
			}

			for page := range uint64(8) {
				e.auditPage(name, k, page, ids, shared, issue)
			}
		}
	}

	return report
}

type reportIssue func(code, severity, field, description string)

func (e *Engine) auditPage(name, k string, page uint64, ids, shared map[string]string, issue reportIssue) {
	r := e.catalog[name].Spec.Resources[k]
	s := state{N: name, R: k, Page: page, ID: "audit00000000000", Seed: "audit00000000000000000", At: e.reference.Unix(), Exp: 4102444800}

	rec := e.record(s, &Event{})
	if !maps.Equal(rec.Fields, e.fields(s)) {
		issue("unstable", "error", "", "Use deterministic generators")
	}

	e.auditFields(s, r, rec, ids, shared, issue)
	e.auditTimeline(rec, issue)

	for _, rel := range slices.Sorted(maps.Keys(rec.Links)) {
		if _, ok := e.decode(strings.TrimPrefix(rec.Links[rel], e.Prefix())); !ok {
			issue("link", "error", rel, "Check target and encoded link length")
		}
	}

	for _, mime := range slices.Sorted(maps.Keys(e.renderers)) {
		body, err := e.renderers[mime](rec)
		if err != nil || len(body) > e.budget.MaxResponseBytes {
			issue("response", "error", mime, "Check renderer and response budget")
		}
	}
}

func (e *Engine) auditFields(s state, r Resource, rec Record, ids, shared map[string]string, issue reportIssue) {
	name, k, page := s.N, s.R, s.Page

	for _, key := range slices.Sorted(maps.Keys(r.Fields)) {
		f := r.Fields[key]
		v := rec.Fields[key]

		entity := f.Entity
		if entity == "" {
			entity = r.Entity
		}

		if f.Generator == "uuid" && !uuidPattern.MatchString(strings.TrimPrefix(v, f.Prefix)) {
			issue("uuid", "error", key, "Generate a valid version 4 UUID")
		}

		if key == "id" {
			identity := fmt.Sprintf("%s/%d", entity, page)
			if entity == "" {
				identity = name + "/" + k + "/" + identity
			}

			if entity == "department" {
				identity = fmt.Sprintf("department/%d", page%uint64(len(e.org.Departments)))
			}

			if prev, ok := ids[v]; ok && prev != identity {
				issue("duplicate_id", "error", key, "Use distinct IDs for different entities")
			}

			ids[v] = identity
		}

		if entity != "" && f.Generator != "enum" {
			slot := fmt.Sprintf("%s/%d/%s", entity, page, f.Generator)
			if f.Generator == "timestamp" {
				slot += "/" + key
			}

			value := strings.TrimPrefix(v, f.Prefix)
			if prior, ok := shared[slot]; ok && prior != value {
				issue("entity_conflict", "error", key, "Use the same field source for this identity")
			}

			shared[slot] = value
		}

		if (f.Generator == "employee.email" || f.Generator == "faker.email") && !strings.HasSuffix(v, "@"+e.org.EmailDomain) {
			issue("email_domain", "error", key, "Use the organization email domain")
		}

		if f.Generator == "timestamp" {
			at, err := time.Parse(time.RFC3339, v)
			if err != nil || at.After(e.reference) {
				issue("timestamp", "error", key, "Use RFC3339 dates at or before the reference time")
			}
		}
	}
}

func (e *Engine) auditTimeline(rec Record, issue reportIssue) {
	status := rec.Fields["status"]
	if status == "archived" && rec.Fields["archived_at"] == "" {
		issue("missing_archive", "error", "archived_at", "Archived records require an archive date")
	}

	for _, key := range slices.Sorted(maps.Keys(rec.Fields)) {
		v := rec.Fields[key]
		if key == "created_at" || !strings.HasSuffix(key, "_at") || rec.Fields["created_at"] == "" {
			continue
		}

		created, err := time.Parse(time.RFC3339, rec.Fields["created_at"])

		at, parseErr := time.Parse(time.RFC3339, v)
		if err != nil || parseErr != nil || at.Before(created) || at.After(e.reference) {
			issue("timeline", "error", key, "Check lifecycle ordering")
		}
	}
}
