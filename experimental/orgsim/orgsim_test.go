package orgsim

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bpradana/utgard"
)

const wrong = "wrong"

func testReference() time.Time {
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
}

// newSource fills in a secret, and a clock that stands at the reference time.
func newSource(tb testing.TB, cfg Config) *Source {
	tb.Helper()

	if cfg.Secret == nil {
		cfg.Secret = secretOf("demo")
	}

	if cfg.Reference.IsZero() {
		cfg.Reference = testReference()
	}

	if cfg.Now == nil {
		cfg.Now = func() time.Time { return cfg.Reference }
	}

	source, err := New(cfg)
	if err != nil {
		tb.Fatal(err)
	}

	return source
}

func secretOf(seed string) []byte {
	return []byte(strings.Repeat(seed+".", 32))[:32]
}

func at(tb testing.TB, source *Source, entity string, index uint64) row {
	tb.Helper()

	return source.values(entity, index, source.now())
}

func TestEveryProfileAndSeedIsConsistent(t *testing.T) {
	t.Parallel()

	profiles := []string{"enterprise", "commerce", "platform", "logistics", "financial-services"}

	for index := range 25 {
		profile := profiles[index%len(profiles)]
		t.Run(fmt.Sprintf("%s-%d", profile, index), func(t *testing.T) {
			t.Parallel()

			source := newSource(t, Config{
				Secret:       secretOf(fmt.Sprint("sample-", index)),
				Organization: Organization{Profile: profile, Holidays: []string{"2023-01-02", "2024-01-01"}},
			})

			assertClean(t, source.Audit(), 90)
			assertClean(t, source.DeepAudit(), 90)
		})
	}
}

func assertClean(t *testing.T, report Report, kinds int) {
	t.Helper()

	if report.Kinds != kinds || len(report.Findings) != 0 {
		t.Errorf("audit of %d kinds: %+v", report.Kinds, report.Findings)
	}
}

// Every collection ends, and a visitor who follows a reference always finds the record.
func TestCollectionsAreFiniteAndReferencesResolve(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{Organization: Organization{Employees: 20}})

	for _, kind := range source.Kinds() {
		checkCollection(t, source, kind)
	}

	_, err := source.Count("unknown")
	if err == nil {
		t.Error("an unknown kind was counted")
	}
}

func checkCollection(t *testing.T, source *Source, kind string) {
	t.Helper()

	count, err := source.Count(kind)
	if err != nil || count == 0 || count > 10_000 {
		t.Fatalf("Count(%q) = %d, %v", kind, count, err)
	}

	for index := range count {
		record, err := source.Record(kind, index)
		if err != nil {
			t.Fatal(err)
		}

		for _, field := range record.Fields {
			checkValue(t, source, kind, field.Value)
		}
	}

	_, err = source.Record(kind, count)
	if err == nil {
		t.Errorf("%s has a record after its end", kind)
	}
}

func checkValue(t *testing.T, source *Source, kind string, value any) {
	t.Helper()

	switch typed := value.(type) {
	case utgard.Ref:
		assertTrue(t, typed.Index < source.count(typed.Kind), kind, "refers to a missing record", typed)
	case time.Time:
		assertTrue(t, typed.Nanosecond() == 0 && typed.Location() == time.UTC, kind, "has the time", typed)
	case []any:
		for _, item := range typed {
			checkValue(t, source, kind, item)
		}
	}
}

func assertTrue(t *testing.T, condition bool, message ...any) {
	t.Helper()

	if !condition {
		t.Error(message...)
	}
}

func TestReplicasAgree(t *testing.T) {
	t.Parallel()

	first, second := newSource(t, Config{}), newSource(t, Config{})
	other := newSource(t, Config{Secret: secretOf("other")})

	for _, kind := range first.Kinds() {
		if !reflect.DeepEqual(at(t, first, kind, 0), at(t, second, kind, 0)) {
			t.Errorf("%s differs between replicas", kind)
		}
	}

	if reflect.DeepEqual(at(t, first, entityEmployee, 1), at(t, other, entityEmployee, 1)) {
		t.Error("two secrets gave the same employee")
	}
}

func TestServesDecoys(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{})
	decoys := make([]utgard.Decoy, 0, len(source.Kinds()))

	for i, kind := range source.Kinds() {
		decoys = append(decoys, utgard.Decoy{
			Path: "/api/" + strings.ReplaceAll(kind, "_", "-"), Kind: kind, ID: uint16(i + 1),
		})
	}

	engine, err := utgard.New(utgard.Config{Secret: secretOf("core"), Decoys: decoys, Source: source})
	if err != nil {
		t.Fatal(err)
	}

	handler := engine.Middleware(http.NotFoundHandler())

	for _, decoy := range decoys {
		var page struct {
			Data []map[string]any `json:"data"`
		}

		err = json.Unmarshal(get(t, handler, decoy.Path), &page)
		if err != nil || len(page.Data) == 0 {
			t.Fatalf("%s: %d records, %v", decoy.Path, len(page.Data), err)
		}

		get(t, handler, fmt.Sprint(decoy.Path, "/", page.Data[0]["id"]))
	}
}

func get(t *testing.T, handler http.Handler, path string) []byte {
	t.Helper()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, recorder.Code, recorder.Body)
	}

	return recorder.Body.Bytes()
}

func TestEmailsComeFromNames(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{Organization: Organization{Employees: 5000, EmailDomain: "shop.internal"}})
	seen := map[any]bool{}

	for index := range source.count(entityEmployee) {
		employee := at(t, source, entityEmployee, index)
		name := strings.ToLower(strings.ReplaceAll(fmt.Sprint(employee["display_name"]), " ", "."))

		if employee["contact"] != name+"@shop.internal" {
			t.Fatalf("%v has the address %v", employee["display_name"], employee["contact"])
		}

		seen[employee["contact"]] = true
	}

	if len(seen) != 5000 {
		t.Errorf("5000 employees share %d addresses", len(seen))
	}
}

func TestEqualNamesGetASuffix(t *testing.T) {
	t.Parallel()

	people := directory{first: []string{"Ada", "Ben", "Cy"}, last: []string{"Dee", "Eng"}}
	seen := map[string]bool{}
	suffixed := 0

	for index := range uint64(15) {
		person := people.person(7, 3, index)
		seen[person.address()] = true

		if person.address() != strings.ToLower(person.first+"."+person.last) {
			suffixed++
		}
	}

	if len(seen) != 15 || suffixed != 9 {
		t.Errorf("15 people have %d addresses, %d with a suffix", len(seen), suffixed)
	}
}

// Statuses follow the clock, but a record keeps its creation time and references.
func TestStatusesFollowTheClock(t *testing.T) {
	t.Parallel()

	now := testReference()
	source := newSource(t, Config{Now: func() time.Time { return now }})
	pending := 0

	for index := range source.count(entityOrder) {
		before := source.values(entityOrder, index, now)
		after := source.values(entityOrder, index, now.AddDate(0, 0, 7))

		assertTrue(t, agree(before, after, "created_at", "customer_id"), "order changed", before, after)
		assertTrue(t, after["status"] != "pending", "order is still pending after a week", after)

		if before["status"] == "pending" {
			pending++
		}
	}

	assertTrue(t, pending > 0, "no order is recent enough to be pending")

	now = now.AddDate(0, 0, 7)
	assertTrue(t, source.now().Equal(now), "the clock does not advance")

	now = now.AddDate(-1, 0, 0)
	assertTrue(t, source.now().Equal(testReference()), "a clock before the reference is used")
}

func TestCompanySettings(t *testing.T) {
	t.Parallel()

	const settings = `workforce:
  teamSize: {min: 2, max: 9}
  managementLevels: 4
  promotionRate: 0
  turnoverRate: 1
communications:
  participantCount: {min: 2, max: 8}
  topics: [purchase order]
business:
  customers: 2
  suppliers: 3
  activeProjects: 2
`

	for _, size := range []int{1, 17, 1_000_000} {
		org, err := LoadOrganization(strings.NewReader(fmt.Sprintf("employees: %d\n%s", size, settings)))
		if err != nil {
			t.Fatal(err)
		}

		source := newSource(t, Config{Organization: org})
		*org.Workforce.TurnoverRate = 0
		org.Communications.Topics[0] = "changed"

		assertTrue(t, *source.org.Workforce.TurnoverRate == 1 && strings.Contains(source.message(2), "purchase order"),
			"a caller can change the settings after New")

		for _, index := range []uint64{0, nonnegative(size - 1), nonnegative(size / 2)} {
			checkTeam(t, source, index)
		}

		assertClean(t, source.DeepAudit(), 90)
	}
}

func checkTeam(t *testing.T, source *Source, index uint64) {
	t.Helper()

	team := source.teamOf(index)
	if team >= source.count(entityTeam) || source.teamStart(team) > index || source.teamStart(team+1) <= index {
		t.Errorf("employee %d is not in team %d", index, team)
	}

	depth := 0
	for employee := index; employee != 0; employee = source.manager(employee) {
		depth++
		if depth > 4 || source.manager(employee) >= employee {
			t.Fatalf("employee %d has an invalid chain of managers", index)
		}
	}
}

func TestSmallCompany(t *testing.T) {
	t.Parallel()

	source := newSource(t, Config{
		Organization: Organization{Employees: 1, Business: Business{ActiveProjects: 1}},
	})
	employee := at(t, source, entityEmployee, 0)
	conversation := at(t, source, entityConversation, 0)

	if employee["job_title"] != "Director of Engineering" || employee["manager_id"] != nil {
		t.Errorf("unexpected only employee %v", employee)
	}

	if !conversation.contains("participants", ref(entityEmployee, 0)) {
		t.Errorf("unexpected conversation %v", conversation)
	}

	if vacant := at(t, source, entityDepartment, 1); vacant["status"] != "vacant" {
		t.Errorf("unexpected department %v", vacant)
	}

	if source.count(entityProject) != 1 || source.count(entityEmployee) != 1 {
		t.Error("unexpected counts")
	}

	assertClean(t, source.DeepAudit(), len(source.Kinds()))
}

func TestInvalidOrganization(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"workforce: {teamSize: {min: 3, max: 2}}",
		"workforce: {turnoverRate: .nan}",
		"workforce: {managementLevels: 9}",
		"communications: {participantCount: {min: 2, max: 50}}",
		"communications: {vocabulary: other}",
		"business: {customers: -1}",
		"teams: [Ops, OPS]",
		"profile: other",
		"employees: 1000001",
		"currency: usd",
		"timezone: Nowhere/Else",
		"emailDomain: not a domain",
		"established: 2030-01-01",
		"established: 2026-01-01",
		"holidays: [tomorrow]",
		"workdays: [7]",
		"startHour: 20",
		"unknown: 1",
		"employees: 1\n---\nemployees: 2",
		strings.Repeat("#", maxOrganizationBytes+1),
	} {
		org, err := LoadOrganization(strings.NewReader(text))
		if err == nil {
			_, err = New(Config{Secret: secretOf("demo"), Organization: org, Reference: testReference()})
		}

		if err == nil {
			t.Errorf("%.60q was accepted", text)
		}
	}
}

// membersLine is where the invalid scenarios insert their change.
const membersLine = "    members:\n"

const contacts = `
apiVersion: utgard/v1
kind: Scenario
metadata: {name: contacts}
spec:
  resources:
    members:
      fields:
        display: {generator: faker.name, prefix: "Member "}
        mail: {generator: faker.email}
        tags: {generator: enum, type: json, values: ['["a", 1]']}
    notes:
      groups: {contacts_members: 3}
      fields:
        member_id: {generator: uuid, entity: contacts_members}
`

func TestCustomScenario(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{"contacts.yaml": {Data: []byte(contacts)}, "README.md": {Data: []byte("ignored")}}
	source := newSource(t, Config{Scenarios: files})
	member := at(t, source, "contacts_members", 1)

	if !strings.HasPrefix(fmt.Sprint(member["display"]), "Member ") ||
		!strings.HasSuffix(fmt.Sprint(member["mail"]), "@"+source.org.EmailDomain) ||
		!reflect.DeepEqual(member["tags"], []any{"a", 1.0}) {
		t.Errorf("unexpected member %v", member)
	}

	if source.count("contacts_notes") != 3*source.count("contacts_members") {
		t.Error("the group size does not set the count")
	}

	if note := at(t, source, "contacts_notes", 5); note["member_id"] != ref("contacts_members", 1) {
		t.Errorf("unexpected note %v", note)
	}

	assertClean(t, source.DeepAudit(), len(source.Kinds()))
}

func TestExamples(t *testing.T) {
	t.Parallel()

	file, err := os.Open("examples/organization.yaml")
	if err != nil {
		t.Fatal(err)
	}

	org, err := LoadOrganization(file)
	if err != nil {
		t.Fatal(err)
	}

	err = file.Close()
	if err != nil {
		t.Fatal(err)
	}

	museum, err := os.ReadFile("examples/museum.yaml")
	if err != nil {
		t.Fatal(err)
	}

	source := newSource(t, Config{
		Organization: org, Scenarios: fstest.MapFS{"museum.yaml": {Data: museum}},
	})
	assertClean(t, source.DeepAudit(), 93)
}

func TestInvalidScenarios(t *testing.T) {
	t.Parallel()

	for name, change := range map[string][2]string{
		"version":               {"utgard/v1", "utgard/v2"},
		"name":                  {"name: contacts", "name: Contacts"},
		"unknown key":           {"metadata:", "extra: 1\nmetadata:"},
		"id field":              {"display:", "id:"},
		"unknown generator":     {"faker.email", "faker.phone"},
		"prefixed reference":    {"uuid,", `uuid, prefix: "x",`},
		"enum without values":   {"{generator: faker.email}", "{generator: enum}"},
		"object value":          {`["a", 1]`, `{"a": 1}`},
		"invalid value":         {`["a", 1]`, `[`},
		"unknown type":          {"type: json", "type: date"},
		"unknown entity":        {"uuid, entity: contacts_members", "uuid, entity: Nobody"},
		"empty group":           {"contacts_members: 3", "contacts_members: 0"},
		"group of itself":       {"groups: {contacts_members: 3}", "groups: {contacts_notes: 3}"},
		"circular groups":       {membersLine, "    members:\n      groups: {contacts_notes: 2}\n"},
		"status without a date": {membersLine, "    members:\n      dated: [closed]\n"},
		"conflicting groups":    {membersLine, "    members:\n      entity: employee\n"},
		"conflicting field": {
			membersLine,
			"    others: {entity: contacts_members, fields: {mail: {generator: faker.word}}}\n    members:\n",
		},
	} {
		text := strings.Replace(contacts, change[0], change[1], 1)
		if text == contacts {
			t.Fatalf("%s: the change does not apply", name)
		}

		_, err := New(Config{Secret: secretOf("demo"), Scenarios: fstest.MapFS{"x.yaml": {Data: []byte(text)}}})
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	_, err := New(Config{Secret: []byte("short")})
	if err == nil {
		t.Error("a short secret was accepted")
	}
}

func FuzzLoadScenario(f *testing.F) {
	f.Add([]byte(contacts))

	museum, err := os.ReadFile("examples/museum.yaml")
	if err != nil {
		f.Fatal(err)
	}

	f.Add(museum)
	f.Fuzz(func(t *testing.T, data []byte) {
		source, err := New(Config{Secret: secretOf("fuzz"), Scenarios: fstest.MapFS{"x.yaml": {Data: data}}})
		if err == nil {
			readLastRecords(t, source)
		}
	})
}

func readLastRecords(t *testing.T, source *Source) {
	t.Helper()

	for _, kind := range source.Kinds() {
		_, err := source.Record(kind, source.count(kind)-1)
		if err != nil {
			t.Fatal(err)
		}
	}
}

// The schema is what an editor checks, so it must list exactly the generators that New accepts.
func TestSchemaListsEveryGenerator(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile("schema/scenario.schema.json")
	if err != nil {
		t.Fatal(err)
	}

	_, list, _ := strings.Cut(string(text), `"enum": [`)
	list, _, _ = strings.Cut(list, "]")

	var listed []string

	err = json.Unmarshal([]byte("["+list+"]"), &listed)
	if err != nil || !slices.Equal(listed, generators()) {
		t.Errorf("schema lists %v, want %v, %v", listed, generators(), err)
	}
}

func TestFakerIsStable(t *testing.T) {
	t.Parallel()

	for name, generate := range fakers() {
		for _, seed := range []uint64{0, 1, 42, math.MaxUint64} {
			if value := generate(newFaker(seed)); value == "" || value != generate(newFaker(seed)) {
				t.Errorf("%s with seed %d is empty or changes", name, seed)
			}
		}
	}
}

func BenchmarkRecord(b *testing.B) {
	for _, size := range []int{480, 1_000_000} {
		source := newSource(b, Config{Organization: Organization{Employees: size}})

		for _, kind := range []string{entityEmployee, entityMessage, entityBuild} {
			b.Run(fmt.Sprintf("%s/%d", kind, size), func(b *testing.B) { benchmarkKind(b, source, kind) })
		}
	}
}

func benchmarkKind(b *testing.B, source *Source, kind string) {
	b.Helper()
	b.ReportAllocs()

	for index := uint64(0); b.Loop(); index++ {
		_, err := source.Record(kind, index%source.count(kind))
		if err != nil {
			b.Fatal(err)
		}
	}
}
