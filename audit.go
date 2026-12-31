package utgard

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Finding describes a reproducible issue without exposing synthetic credentials.
type Finding struct {
	Seed     string `json:"seed,omitempty"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Scenario string `json:"scenario"`
	Resource string `json:"resource"`
	Field    string `json:"field"`
	Message  string `json:"message"`
}

// AuditReport covers the selected graph.
type AuditReport struct {
	Reachable int       `json:"reachable"`
	Scenarios int       `json:"scenarios"`
	Resources int       `json:"resources"`
	Findings  []Finding `json:"findings"`
}

var uuidPattern = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

// Audit samples the compiled graph without invoking middleware, recording activity or issuing tokens.
func (e *Engine) Audit() AuditReport {
	report := AuditReport{Scenarios: len(e.enabled), Findings: []Finding{}}
	shared := map[string]string{}
	ids := map[string]string{}

	shapes := map[string]int{}

	reachable := e.reachable()
	for _, name := range slices.Sorted(maps.Keys(e.enabled)) {
		spec := e.catalog[name].Spec
		for _, k := range slices.Sorted(maps.Keys(spec.Resources)) {
			report.Resources++
			seen := map[string]bool{}
			issue := func(code, level, field, msg string) {
				if seen[code+"/"+field] {
					return
				}

				seen[code+"/"+field] = true
				report.Findings = append(report.Findings, Finding{Code: code, Severity: level, Scenario: name, Resource: k, Field: field, Message: msg, Seed: e.previewSeed})
			}

			r := spec.Resources[k]
			shape := strings.Join(slices.Sorted(maps.Keys(r.Fields)), ",")

			shapes[shape]++
			if shapes[shape] == 10 {
				issue("repeated_schema", "warning", "", "Ten resources share the same field names")
			}

			if reachable[name+"."+k] {
				report.Reachable++
			} else {
				issue("unreachable", "warning", "", "Add a relation from the entry graph")
			}

			if slices.Equal(r.Fields["status"].Values, []string{"active", "pending", "archived"}) {
				issue("generic_status", "warning", "status", "Choose states specific to the resource")
			}

			pages := uint64(8)
			if count := e.businessCount(r.Entity); count > 0 {
				pages = min(pages, count)
			}

			switch r.Entity {
			case "employee":
				pages = min(pages, uint64(max(1, e.org.Employees)))
			case "organizations_teams":
				pages = min(pages, e.teamCount())
			}

			for page := range pages {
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

	for path := range e.bindings {
		if route := strings.TrimPrefix(path, e.base+"/"); len(route) > len(s.Entry) {
			s.Entry = route
		}
	}

	rec := e.record(s, &Event{}, e.link)
	if !reflect.DeepEqual(rec.Fields, e.values(s)) {
		issue("unstable", "error", "", "Use deterministic generators")
	}

	e.auditFields(s, r, rec, ids, shared, issue)
	e.auditTimeline(rec, issue)

	for _, rel := range slices.Sorted(maps.Keys(rec.Links)) {
		dst, ok := e.decode(strings.TrimPrefix(rec.Links[rel], e.Prefix()))
		if !ok {
			issue("link", "error", rel, "Check target and encoded link length")
			continue
		}

		if rel == "next" && rec.Fields["id"] != nil && reflect.DeepEqual(rec.Fields["id"], e.values(dst)["id"]) {
			issue("pagination_loop", "error", rel, "Pagination repeats the current record")
		}

		if rel == "next" || rel == "recent" {
			continue
		}

		entity := e.catalog[dst.N].Spec.Resources[dst.R].Entity
		if entity == "" {
			continue
		}

		for field, f := range r.Fields {
			if f.Entity == entity && f.Generator == "uuid" && f.Prefix == "" {
				target := e.fields(dst)
				if id, exists := target["id"]; exists && rec.Fields[field] != id {
					issue("foreign_key", "error", field, "Linked record has a different identity")
				}
			}
		}

		if r.Entity == "deployments_rollouts" && entity == "build" {
			build := e.fields(dst)
			if !validDeployment(build, rec.Fields) {
				issue("build_order", "error", rel, "Deployment requires a prior successful build")
			}
		}
	}

	if !e.stateless {
		for rel, url := range rec.Links {
			rec.Links[rel] = e.Prefix() + enc.EncodeToString(sign(e.secret, url))
		}
	}

	if e.tokens[name] && k == e.catalog[name].Spec.Entry {
		rec.Fields["api_key"] = strings.Repeat("A", 22)
	}

	for _, mime := range slices.Sorted(maps.Keys(e.renderers)) {
		body, err := auditRender(e.renderers[mime], rec)
		if err == nil && mime == "application/json" {
			links, ok := renderedNavigation(body, rec)
			if !ok || !maps.Equal(links, rec.Links) {
				issue("rendered_links", "error", mime, "JSON response must preserve record identity and navigation")
			}
		}

		if err != nil || len(body) > e.budget.MaxResponseBytes {
			issue("response", "error", mime, "Check renderer and response budget")
		}
	}
}

func (e *Engine) auditFields(s state, r Resource, rec Record, ids, shared map[string]string, issue reportIssue) {
	name, k, page := s.N, s.R, s.Page

	for _, key := range slices.Sorted(maps.Keys(r.Fields)) {
		f := r.Fields[key]
		v := fmt.Sprint(rec.Fields[key])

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

			if entity == "employee" {
				identity = fmt.Sprintf("employee/%d", page%uint64(max(1, e.org.Employees)))
			}

			if entity == "organization" {
				identity = "organization"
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
			slot := fmt.Sprintf("%s/%d/%s", entity, e.recordIndex(s, r.Entity, entity), f.Generator)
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
	if status == "archived" && rec.Fields["archived_at"] == nil {
		issue("missing_archive", "error", "archived_at", "Archived records require an archive date")
	}

	for _, key := range slices.Sorted(maps.Keys(rec.Fields)) {
		v := fmt.Sprint(rec.Fields[key])
		if key == "created_at" || !strings.HasSuffix(key, "_at") || rec.Fields["created_at"] == nil {
			continue
		}

		created, err := time.Parse(time.RFC3339, fmt.Sprint(rec.Fields["created_at"]))

		at, parseErr := time.Parse(time.RFC3339, v)

		wrongOrder := at.Before(created)
		if key == "committed_at" {
			wrongOrder = !at.Before(created)
		}

		if err != nil || parseErr != nil || wrongOrder || at.After(e.reference) {
			issue("timeline", "error", key, "Check lifecycle ordering")
		}
	}
}

// Traverse only links actually rendered from configured discovery routes.
func (e *Engine) reachable() map[string]bool {
	seen := map[string]bool{}

	var queue []state
	for _, n := range e.bindings {
		queue = append(queue, state{N: n, R: e.catalog[n].Spec.Entry, At: e.reference.Unix()})
	}

	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]

		key := s.N + "." + s.R
		if seen[key] {
			continue
		}

		seen[key] = true

		rec := e.record(s, &Event{}, e.link)

		body, err := auditRender(e.renderers["application/json"], rec)
		if err != nil {
			continue
		}

		links, _ := renderedNavigation(body, rec)
		for _, link := range links {
			if dst, ok := e.decode(strings.TrimPrefix(link, e.Prefix())); ok {
				queue = append(queue, dst)
			}
		}
	}

	return seen
}

func validDeployment(build map[string]string, rollout map[string]any) bool {
	if build["project_id"] != rollout["project_id"] || build["id"] != rollout["build_id"] {
		return false
	}

	if build["status"] == "failed" {
		return rollout["status"] == "blocked"
	}

	return build["status"] == "passed" && build["passed_at"] != "" && build["passed_at"] <= fmt.Sprint(rollout["created_at"]) && rollout["status"] != "blocked"
}

func auditRender(render Renderer, r Record) (body []byte, err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("renderer panicked")
		}
	}()

	r.Fields = maps.Clone(r.Fields)
	r.Links = maps.Clone(r.Links)

	return render(r)
}

// A custom JSON envelope may rename fields or wrap links in arrays.
// Only count declared destinations that survive serialization.
func renderedNavigation(body []byte, rec Record) (map[string]string, bool) {
	var root any
	if json.Unmarshal(body, &root) != nil {
		return nil, false
	}

	values := map[string]bool{}

	var collect func(any)

	collect = func(v any) {
		switch val := v.(type) {
		case string:
			values[val] = true
		case map[string]any:
			for _, item := range val {
				collect(item)
			}
		case []any:
			for _, item := range val {
				collect(item)
			}
		}
	}
	collect(root)

	links := map[string]string{}

	for key, url := range rec.Links {
		if values[url] {
			links[key] = url
		}
	}

	id, isString := rec.Fields["id"].(string)

	return links, !isString || values[id]
}
