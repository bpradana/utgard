package utgard

import (
	"cmp"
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
		for _, resourceKey := range slices.Sorted(maps.Keys(spec.Resources)) {
			report.Resources++
			issue := e.reporter(&report, name, resourceKey)
			resource := spec.Resources[resourceKey]
			checkResourceShape(resource, shapes, issue)
			checkReachable(&report, reachable[name+"."+resourceKey], issue)

			pages := e.auditCount(resource.Entity, 8)
			for page := range pages {
				e.auditPage(name, resourceKey, page, ids, shared, issue)
			}
		}
	}

	return report
}

type reportIssue func(code, severity, field, description string)

func (e *Engine) auditPage(name, resourceKey string, page uint64, ids, shared map[string]string, issue reportIssue) {
	resource := e.catalog[name].Spec.Resources[resourceKey]
	s := state{
		N:    name,
		R:    resourceKey,
		Page: page,
		ID:   "audit00000000000",
		Seed: "audit00000000000000000",
		At:   e.reference.Unix(),
		Exp:  4102444800,
	}

	for path := range e.bindings {
		if route := strings.TrimPrefix(path, e.base+"/"); len(route) > len(s.Entry) {
			s.Entry = route
		}
	}

	rec := e.record(s, &Event{}, e.link)
	if !reflect.DeepEqual(rec.Fields, e.values(s)) {
		issue("unstable", "error", "", "Use deterministic generators")
	}

	e.auditFields(s, resource, rec, ids, shared, issue)
	e.auditTimeline(rec, issue)

	e.auditLinks(resource, rec, issue)
	e.auditRepresentation(name, resourceKey, rec, issue)
}

func (e *Engine) auditLinks(resource Resource, rec Record, issue reportIssue) {
	for _, rel := range slices.Sorted(maps.Keys(rec.Links)) {
		dst, ok := e.decode(strings.TrimPrefix(rec.Links[rel], e.Prefix()))
		if !ok {
			issue("link", "error", rel, "Check target and encoded link length")

			continue
		}

		e.auditRelation(resource, rec, rel, dst, issue)
	}
}

func (e *Engine) auditRelation(resource Resource, rec Record, rel string, dst state, issue reportIssue) {
	if rel == nextEdge && e.repeatsRecord(rec, dst) {
		issue("pagination_loop", "error", rel, "Pagination repeats the current record")
	}

	if rel == nextEdge || rel == "recent" {
		return
	}

	e.auditTarget(resource, rec, rel, dst, issue)
}

func (e *Engine) auditTarget(resource Resource, rec Record, rel string, dst state, issue reportIssue) {
	entity := e.catalog[dst.N].Spec.Resources[dst.R].Entity
	if entity == "" {
		return
	}

	if resource.Entity == entityDeploymentsRollouts &&
		entity == entityBuild &&
		!validDeployment(e.fields(dst), rec.Fields) {
		issue("build_order", "error", rel, "Deployment requires a prior successful build")
	}

	e.auditForeignKeys(entity, resource, rec, dst, issue)
}

func (e *Engine) auditForeignKeys(entity string, resource Resource, rec Record, dst state, issue reportIssue) {
	for fieldName, field := range resource.Fields {
		if field.Entity == entity && field.Generator == "uuid" && field.Prefix == "" {
			target := e.fields(dst)
			if id, exists := target["id"]; exists && rec.Fields[fieldName] != id {
				issue("foreign_key", "error", fieldName, "Linked record has a different identity")
			}
		}
	}
}

func (e *Engine) auditRepresentation(name, resourceKey string, rec Record, issue reportIssue) {
	if !e.stateless {
		for rel, url := range rec.Links {
			rec.Links[rel] = e.Prefix() + enc().EncodeToString(sign(e.secret, url))
		}
	}

	if e.tokens[name] && resourceKey == e.catalog[name].Spec.Entry {
		rec.Fields["api_key"] = strings.Repeat("A", 22)
	}

	for _, mime := range slices.Sorted(maps.Keys(e.renderers)) {
		e.auditResponse(mime, rec, issue)
	}
}

func (e *Engine) auditResponse(mime string, rec Record, issue reportIssue) {
	body, err := auditRender(e.renderers[mime], rec)
	if err == nil && mime == fallback {
		links, ok := renderedNavigation(body, rec)
		if !ok || !maps.Equal(links, rec.Links) {
			issue("rendered_links", "error", mime, "JSON response must preserve record identity and navigation")
		}
	}

	if err != nil || len(body) > e.budget.MaxResponseBytes {
		issue("response", "error", mime, "Check renderer and response budget")
	}
}

func (e *Engine) auditFields(s state, resource Resource, rec Record, ids, shared map[string]string, issue reportIssue) {
	for _, key := range slices.Sorted(maps.Keys(resource.Fields)) {
		field := resource.Fields[key]
		raw := fmt.Sprint(rec.Fields[key])

		entity := cmp.Or(field.Entity, resource.Entity)

		if invalidUUID(field, raw) {
			issue("uuid", "error", key, "Generate a valid version 4 UUID")
		}

		if key == "id" {
			e.auditIdentity(s, entity, key, raw, ids, issue)
		}

		if entity != "" && field.Generator != enumGenerator {
			e.auditShared(s, resource, field, entity, key, raw, shared, issue)
		}

		e.auditFormat(field, key, raw, issue)
	}
}

func (e *Engine) auditIdentity(s state, entity, key, raw string, ids map[string]string, issue reportIssue) {
	name, resourceKey, page := s.N, s.R, s.Page

	identity := fmt.Sprintf("%s/%d", entity, page)
	if entity == "" {
		identity = name + "/" + resourceKey + "/" + identity
	}

	if entity == entityEmployee {
		identity = fmt.Sprintf("employee/%d", page%uint64(max(1, e.org.Employees)))
	}

	if entity == entityOrganization {
		identity = entityOrganization
	}

	if entity == entityDepartment {
		identity = fmt.Sprintf("department/%d", page%uint64(len(e.org.Departments)))
	}

	if prev, ok := ids[raw]; ok && prev != identity {
		issue("duplicate_id", "error", key, "Use distinct IDs for different entities")
	}

	ids[raw] = identity
}

func (e *Engine) auditShared(s state, resource Resource,
	field Field, entity, key, raw string, shared map[string]string, issue reportIssue,
) {
	slot := fmt.Sprintf("%s/%d/%s", entity, e.recordIndex(s, resource.Entity, entity), field.Generator)
	if field.Generator == timestampGenerator {
		slot += "/" + key
	}

	value := strings.TrimPrefix(raw, field.Prefix)
	if prior, ok := shared[slot]; ok && prior != value {
		issue("entity_conflict", "error", key, "Use the same field source for this identity")
	}

	shared[slot] = value
}

func (e *Engine) auditFormat(field Field, key, raw string, issue reportIssue) {
	if (field.Generator == "employee.email" ||
		field.Generator == "faker.email") &&
		!strings.HasSuffix(raw, "@"+e.org.EmailDomain) {
		issue("email_domain", "error", key, "Use the organization email domain")
	}

	if field.Generator == timestampGenerator {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil || at.After(e.reference) {
			issue(timestampGenerator, "error", key, "Use RFC3339 dates at or before the reference time")
		}
	}
}

func (e *Engine) auditTimeline(rec Record, issue reportIssue) {
	status := rec.Fields["status"]
	if status == "archived" && rec.Fields["archived_at"] == nil {
		issue("missing_archive", "error", "archived_at", "Archived records require an archive date")
	}

	for _, key := range slices.Sorted(maps.Keys(rec.Fields)) {
		raw := fmt.Sprint(rec.Fields[key])
		if key == "created_at" || !strings.HasSuffix(key, "_at") || rec.Fields["created_at"] == nil {
			continue
		}

		e.auditOrder(key, raw, rec, issue)
	}
}

func (e *Engine) auditOrder(key, raw string, rec Record, issue reportIssue) {
	created, err := time.Parse(time.RFC3339, fmt.Sprint(rec.Fields["created_at"]))

	at, parseErr := time.Parse(time.RFC3339, raw)

	wrongOrder := at.Before(created)
	if key == "committed_at" {
		wrongOrder = !at.Before(created)
	}

	if err != nil || parseErr != nil || wrongOrder || at.After(e.reference) {
		issue("timeline", "error", key, "Check lifecycle ordering")
	}
}

// Traverse only links actually rendered from configured discovery routes.
func (e *Engine) reachable() map[string]bool {
	seen := map[string]bool{}

	var queue []state
	for _, scenario := range e.bindings {
		queue = append(queue, state{N: scenario, R: e.catalog[scenario].Spec.Entry, At: e.reference.Unix()})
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

		body, err := auditRender(e.renderers[fallback], rec)
		if err != nil {
			continue
		}

		links, _ := renderedNavigation(body, rec)
		queue = e.enqueueLinks(queue, links)
	}

	return seen
}

func (e *Engine) enqueueLinks(queue []state, links map[string]string) []state {
	for _, link := range links {
		if dst, ok := e.decode(strings.TrimPrefix(link, e.Prefix())); ok {
			queue = append(queue, dst)
		}
	}

	return queue
}

func validDeployment(build map[string]string, rollout map[string]any) bool {
	if build["project_id"] != rollout["project_id"] || build["id"] != rollout["build_id"] {
		return false
	}

	if build["status"] == statusFailed {
		return rollout["status"] == "blocked"
	}

	return build["status"] == "passed" &&
		build["passed_at"] != "" &&
		build["passed_at"] <= fmt.Sprint(rollout["created_at"]) &&
		rollout["status"] != "blocked"
}

func auditRender(render Renderer, resource Record) ([]byte, error) {
	var (
		body []byte
		err  error
	)

	func() {
		defer func() {
			if recover() != nil {
				err = configError("renderer panicked")
			}
		}()

		resource.Fields = maps.Clone(resource.Fields)
		resource.Links = maps.Clone(resource.Links)
		body, err = render(resource)
	}()

	return body, err
}

// A custom JSON envelope may rename fields or wrap links in arrays.
// Only count declared destinations that survive serialization.
func renderedNavigation(body []byte, rec Record) (map[string]string, bool) {
	var root any
	if json.Unmarshal(body, &root) != nil {
		return nil, false
	}

	values := map[string]bool{}

	collectValues(root, values)

	links := map[string]string{}

	for key, url := range rec.Links {
		if values[url] {
			links[key] = url
		}
	}

	id, isString := rec.Fields["id"].(string)

	return links, !isString || values[id]
}

func checkResourceShape(resource Resource, shapes map[string]int, issue reportIssue) {
	shape := strings.Join(slices.Sorted(maps.Keys(resource.Fields)), ",")

	shapes[shape]++

	const repeatLimit = 10
	if shapes[shape] == repeatLimit {
		issue("repeated_schema", "warning", "", "Ten resources share the same field names")
	}

	if slices.Equal(resource.Fields["status"].Values, []string{statusActive, "pending", "archived"}) {
		issue("generic_status", "warning", "status", "Choose states specific to the resource")
	}
}

func (e *Engine) auditCount(entity string, pages uint64) uint64 {
	if count := e.businessCount(entity); count > 0 {
		pages = min(pages, count)
	}

	switch entity {
	case entityEmployee:
		pages = min(pages, uint64(max(1, e.org.Employees)))
	case entityOrganizationsTeams:
		pages = min(pages, e.teamCount())
	}

	return pages
}

func (e *Engine) reporter(report *AuditReport, name, resourceKey string) reportIssue {
	seen := map[string]bool{}

	return func(code, level, field, msg string) {
		if seen[code+"/"+field] {
			return
		}

		seen[code+"/"+field] = true
		report.Findings = append(report.Findings, Finding{
			Code:     code,
			Severity: level,
			Scenario: name,
			Resource: resourceKey,
			Field:    field,
			Message:  msg,
			Seed:     e.previewSeed,
		})
	}
}

func collectValues(raw any, values map[string]bool) {
	switch val := raw.(type) {
	case string:
		values[val] = true
	case map[string]any:
		for _, item := range val {
			collectValues(item, values)
		}
	case []any:
		for _, item := range val {
			collectValues(item, values)
		}
	}
}

func checkReachable(report *AuditReport, found bool, issue reportIssue) {
	if found {
		report.Reachable++
	} else {
		issue("unreachable", "warning", "", "Add a relation from the entry graph")
	}
}

func (e *Engine) repeatsRecord(rec Record, dst state) bool {
	return rec.Fields["id"] != nil && reflect.DeepEqual(rec.Fields["id"], e.values(dst)["id"])
}

func invalidUUID(field Field, value string) bool {
	return field.Generator == "uuid" && !uuidPattern.MatchString(strings.TrimPrefix(value, field.Prefix))
}
