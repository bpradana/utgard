package utgard

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Organization overrides the synthetic tenant. Use only fictional values and an owned domain.
type Organization struct {
	Workforce      Workforce      `json:"workforce"`
	Business       Business       `json:"business"`
	Communications Communications `json:"communications"`
	Profile        string         `json:"profile"`
	Employees      int            `json:"employees"`
	Holidays       []string       `json:"holidays"`
	StartHour      int            `json:"startHour"      yaml:"startHour"`
	EndHour        int            `json:"endHour"        yaml:"endHour"`
	Established    string         `json:"established"`
	Name           string         `json:"name"`
	EmailDomain    string         `json:"emailDomain"    yaml:"emailDomain"`
	Currency       string         `json:"currency"`
	Timezone       string         `json:"timezone"`
	Teams          []string       `json:"teams"`
	Locations      []string       `json:"locations"`
	Workdays       []time.Weekday `json:"workdays"`
	Departments    []string       `json:"departments"`
}

type worldConfig struct {
	org         Organization
	events      map[string]eventOffset
	profile     string
	holidays    map[string]bool
	worldSeed   string
	groups      map[string]map[string]uint64
	reference   time.Time
	customTime  bool
	orgErr      error
	zone        *time.Location
	established time.Time
	opening     time.Time
	live        bool
}

// WithOrganization sets a partial tenant profile.
func WithOrganization(org Organization) Option {
	return func(e *Engine) {
		e.org = org
		e.org.cloneSettings()
		e.org.Holidays = slices.Clone(org.Holidays)
		e.org.Teams = slices.Clone(org.Teams)
		e.org.Locations = slices.Clone(org.Locations)
		e.org.Workdays = slices.Clone(org.Workdays)

		e.org.Departments = slices.Clone(org.Departments)
		if org.EmailDomain != "" {
			WithEmailDomain(org.EmailDomain)(e)
		}
	}
}

// WithOrganizationFS loads one trusted YAML or JSON profile at engine construction.
func WithOrganizationFS(files fs.FS, path string) Option {
	return func(e *Engine) {
		var org Organization

		e.orgErr = readProfile(files, path, &org)
		if e.orgErr == nil {
			WithOrganization(org)(e)
		}
	}
}

func readProfile(files fs.FS, path string, org *Organization) error {
	file, err := files.Open(path)
	if err != nil {
		return fmt.Errorf("read organization %s: %w", path, err)
	}

	data, err := io.ReadAll(io.LimitReader(file, profileLimit+1))

	err = errors.Join(err, file.Close())
	if err != nil {
		return fmt.Errorf("read organization %s: %w", path, err)
	}

	if len(data) > profileLimit {
		return configError("organization exceeds 64 KiB")
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	err = decoder.Decode(org)
	if err != nil {
		return fmt.Errorf("read organization %s: %w", path, err)
	}

	if !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return configError("expected a single organization")
	}

	return nil
}

// WithOrganizationSeed decouples synthetic identity from link key rotation.
func WithOrganizationSeed(seed string) Option { return func(e *Engine) { e.worldSeed = seed } }

// WithClock supplies the observation clock. Link expiration still uses real time.
func WithClock(clock func() time.Time) Option { return func(e *Engine) { e.now = clock } }

// WithReferenceTime fixes the synthetic timeline independently of real link expiry.
func WithReferenceTime(t time.Time) Option { return func(e *Engine) { e.reference = t.UTC() } }

// Organization returns a copy of the resolved profile.
func (e *Engine) Organization() Organization {
	org := e.org
	org.cloneSettings()
	org.Holidays = slices.Clone(org.Holidays)
	org.Teams = slices.Clone(org.Teams)
	org.Locations = slices.Clone(org.Locations)
	org.Workdays = slices.Clone(org.Workdays)
	org.Departments = slices.Clone(org.Departments)

	return org
}

func worldGenerators() []string {
	return []string{
		"employee.title",
		"business.text",
		"office.name",
		"business.unit",
		"employee.role",
		"employee.manager",
		"business.partner",
		"team.name",
		"location.name",
		"organization.name",
		"organization.currency",
		"organization.timezone",
		"department.name",
		"employee.email",
		"invoice.total",
		"invoice.quantity",
		"invoice.unit_price",
	}
}

func (e *Engine) initWorld() error {
	if e.orgErr != nil {
		return e.orgErr
	}

	e.initWorldSeed()
	e.events = eventOffsets()

	err := e.initProfile()
	if err != nil {
		return err
	}

	err = e.companyDefaults()
	if err != nil {
		return err
	}

	err = e.initCalendar()
	if err != nil {
		return err
	}

	err = e.initDirectory()
	if err != nil {
		return err
	}

	return e.initRelations()
}

func (e *Engine) initWorldSeed() {
	if e.reference.IsZero() {
		e.live = e.previewSeed == ""

		clock := e.now
		if clock == nil {
			clock = time.Now
		}

		e.reference = clock().UTC().Truncate(24 * time.Hour)
		if e.previewSeed != "" {
			e.reference = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		}
	}

	if e.worldSeed == "" {
		e.worldSeed = enc().EncodeToString(sign(e.secret, "organization/"+e.previewSeed))
	}
}

func (e *Engine) companyDefaults() error {
	org := &e.org
	if org.Name == "" {
		org.Name = e.generators["faker.company"](fieldSeed(e.worldSeed, "company", 0, "name"))
	}

	if org.Currency == "" {
		org.Currency = "USD"
	}

	if org.Timezone == "" {
		org.Timezone = "UTC"
	}

	zone, err := time.LoadLocation(org.Timezone)
	if err != nil {
		return fmt.Errorf("load timezone: %w", err)
	}

	e.zone = zone

	return e.establish()
}

func (e *Engine) establish() error {
	org := &e.org

	var err error

	zone := e.zone

	if org.Established == "" {
		org.Established = "2023-01-01"
		if e.reference.Year() < previewYear {
			org.Established = e.reference.AddDate(-3, 0, 0).Format(time.DateOnly)
		}
	}

	e.established, err = time.ParseInLocation(time.DateOnly, org.Established, zone)
	if err != nil || e.established.After(e.reference) {
		return configError("invalid establishment date or date after reference")
	}

	return nil
}

func (e *Engine) initCalendar() error {
	org := &e.org
	if len(org.Locations) == 0 {
		org.Locations = []string{"Harbor Point", "West Park"}
	}

	if len(org.Workdays) == 0 {
		org.Workdays = []time.Weekday{1, 2, 3, 4, 5}
	}

	for _, day := range org.Workdays {
		if day < 0 || day > 6 {
			return configError("invalid working day")
		}
	}

	first := e.established
	for !e.workingDay(first) {
		first = first.AddDate(0, 0, 1)
	}

	e.opening = time.Date(first.Year(), first.Month(), first.Day(), org.StartHour, 0, 0, 0, e.zone).UTC()

	end := time.Date(first.Year(), first.Month(), first.Day(), org.EndHour, 0, 0, 0, e.zone)
	if end.Add(3 * time.Hour).After(e.reference) {
		return configError("calendar needs a completed workday before the reference time")
	}

	return nil
}

func (e *Engine) initDirectory() error {
	org := &e.org

	err := org.validateDirectory()
	if err != nil {
		return err
	}

	org.EmailDomain = e.domain
	if org.EmailDomain == "" {
		org.EmailDomain = "example.invalid"
	}

	e.defaultDepartments()

	if len(org.Departments) > directoryLimit {
		return configError("too many departments")
	}

	return org.resolveSettings()
}

func (org *Organization) validateDirectory() error {
	for _, names := range [][]string{org.Teams, org.Locations} {
		if len(names) > directoryLimit {
			return configError("too many profile entries")
		}
	}

	if len(org.Currency) != 3 ||
		strings.Trim(org.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" ||
		len(org.Name) > directoryLimit {
		return configError("invalid organization currency or name")
	}

	return nil
}

func (e *Engine) defaultDepartments() {
	org := &e.org
	if len(org.Departments) == 0 {
		org.Departments = []string{"Engineering", "Operations", "Support"}

		switch e.preset {
		case enterpriseProfile, "all":
			org.Departments = append(org.Departments, "Finance", "Sales", "People")
		case commerceProfile:
			org.Departments = append(org.Departments, "Fulfillment", "Procurement")
		case platformProfile:
			org.Departments = append(org.Departments, "Reliability", "Infrastructure")
		}
	}
}

func (e *Engine) initRelations() error {
	e.groups = map[string]map[string]uint64{}
	for scenario, p := range e.catalog {
		for key, resource := range p.Spec.Resources {
			err := e.validateResourceEdges(scenario, key, resource)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (e *Engine) validateResourceEdges(scenario, key string, resource Resource) error {
	err := e.validateResourceFields(scenario, key, resource)
	if err != nil {
		return err
	}

	for _, target := range resource.Related {
		pack, res, _ := strings.Cut(target, ".")
		if _, ok := e.catalog[pack].Spec.Resources[res]; !ok {
			return configError(fmt.Sprintf("%s.%s: unknown destination %q", scenario, key, target))
		}
	}

	return e.configureGroups(scenario, key, resource)
}

func (e *Engine) configureGroups(scenario, key string, resource Resource) error {
	if resource.Entity != "" && !nameRE.MatchString(resource.Entity) || len(resource.Related) > 16 {
		return configError(fmt.Sprintf("%s.%s: invalid entity or relation count", scenario, key))
	}

	for parent, size := range resource.Groups {
		if invalidGroup(resource.Entity, parent, size) {
			return configError(fmt.Sprintf("%s.%s: invalid entity group", scenario, key))
		}

		err := e.registerGroup(resource, parent, size)
		if err != nil {
			return err
		}
	}

	return nil
}

func (e *Engine) registerGroup(resource Resource, parent string, size uint64) error {
	if e.groups[resource.Entity] == nil {
		e.groups[resource.Entity] = map[string]uint64{}
	}

	if e.groups[parent][resource.Entity] != 0 ||
		e.groups[resource.Entity][parent] != 0 &&
			e.groups[resource.Entity][parent] != size {
		return configError("conflicting groups for " + resource.Entity)
	}

	e.groups[resource.Entity][parent] = size

	return nil
}

func invalidGroup(entity, parent string, size uint64) bool {
	return size == 0 || size > 1000 || !nameRE.MatchString(parent) || entity == "" || parent == entity
}

func (e *Engine) validateResourceFields(scenario, key string, resource Resource) error {
	for _, field := range resource.Fields {
		if field.Entity != "" && !nameRE.MatchString(field.Entity) {
			return configError(fmt.Sprintf("%s.%s: invalid field entity", scenario, key))
		}
	}

	for _, status := range resource.Dated {
		if !nameRE.MatchString(status) ||
			!slices.Contains(resource.Fields["status"].Values, status) ||
			resource.Fields["created_at"].Generator != timestampGenerator {
			return configError(fmt.Sprintf("%s.%s: invalid dated status %q", scenario, key, status))
		}
	}

	return nil
}

func fieldSeed(seed, entity string, index uint64, key string) uint64 {
	// Build the hash input on the stack for typical entity and field names.
	var buf [160]byte

	data := append(buf[:0], seed...)
	data = append(data, '/')
	data = append(data, entity...)
	data = append(data, '/')
	data = strconv.AppendUint(data, index, 10)
	data = append(data, '/')
	data = append(data, key...)
	h := sha256.Sum256(data)

	return binary.BigEndian.Uint64(h[:])
}

func timestamp(x uint64) string { return createdAt(time.Now().Unix(), x) }

func createdAt(at int64, x uint64) string {
	return time.Unix(at-secondsPerDay-int64(x%(historyLength*secondsPerDay)), 0).UTC().Format(time.RFC3339)
}

func (e *Engine) fields(s state) map[string]string {
	resource := e.catalog[s.N].Spec.Resources[s.R]

	if persistentEntity(resource.Entity) {
		s.Day = 0
		s.Page = e.entityIndex(resource.Entity, resource.Entity, s.Page)
	}

	fields := make(map[string]string, len(resource.Fields))
	for key, field := range resource.Fields {
		fields[key] = field.Prefix + e.fieldValue(s, resource.Entity, key, field)
	}

	e.lifecycle(s, resource, fields)

	return fields
}

func (e *Engine) related(s state) (state, bool) {
	var result state

	for _, target := range e.catalog[s.N].Spec.Resources[s.R].Related {
		scenario, resource, _ := strings.Cut(target, ".")
		if !e.enabled[scenario] {
			continue
		}

		if result.N == "" || scenario == s.Prefer {
			result = s
			result.N = scenario
			result.R = resource
			source := e.catalog[s.N].Spec.Resources[s.R].Entity
			result.Page = e.recordIndex(s, source, e.catalog[scenario].Spec.Resources[resource].Entity)
		}

		if scenario == s.Prefer {
			break
		}
	}

	return result, result.N != ""
}

func (e *Engine) fieldValue(s state, resourceEntity, key string, field Field) string {
	entity := cmp.Or(field.Entity, resourceEntity)
	index := e.recordIndex(s, resourceEntity, entity)
	seed, entity, hashKey := e.fieldIdentity(s, entity, key, field.Generator)

	return e.generatedValue(s, seed, entity, hashKey, index, field)
}

func (e *Engine) fieldIdentity(s state, entity, fieldName, generator string) (string, string, string) {
	seed, key := e.worldSeed, generator
	if entity == "" {
		seed, entity, key = s.Seed, s.N+"/"+s.R, fieldName
	} else if generator == enumGenerator || generator == timestampGenerator {
		key = fieldName
	}

	if s.Day != 0 && !persistentEntity(entity) {
		seed += "/" + strconv.FormatInt(s.Day, 10)
	}

	return seed, entity, key
}

func (e *Engine) generatedValue(s state, seed, entity, key string, index uint64, field Field) string {
	switch field.Generator {
	case enumGenerator:
		return field.Values[fieldSeed(seed, entity, index, key)%uint64(len(field.Values))]
	case "business.text":
		return e.textValue(entity, seed, key, index)
	case "invoice.total", "invoice.quantity", "invoice.unit_price":
		return invoiceValue(field.Generator, seed, index)
	case timestampGenerator:
		if !e.customTime {
			return e.creation(s, entity, index).Format(time.RFC3339)
		}
	default:
		if value, ok := e.organizationValue(field.Generator, seed, entity, index); ok {
			return value
		}
	}

	return e.generators[field.Generator](fieldSeed(seed, entity, index, key))
}

func (e *Engine) organizationValue(generator, seed, entity string, index uint64) (string, bool) {
	switch generator {
	case "office.name":
		return e.org.Locations[e.teamOf(index)%uint64(len(e.org.Locations))], true
	case "business.unit":
		return e.org.Name + " " + e.org.Locations[index%uint64(len(e.org.Locations))], true
	case "business.partner":
		return e.org.Profile + " " + e.generators["faker.company"](fieldSeed(seed, entity, index, "partner")), true
	case "organization.name":
		return e.org.Name, true
	case "organization.currency":
		return e.org.Currency, true
	case "organization.timezone":
		return e.org.Timezone, true
	default:
		return e.directoryValue(generator, seed, index)
	}
}

func (e *Engine) directoryValue(generator, seed string, index uint64) (string, bool) {
	switch generator {
	case "employee.title":
		return e.jobTitle(index), true
	case "employee.role":
		return e.employeeRole(index), true
	case "employee.manager":
		return e.managerID(index), true
	case "team.name":
		return e.org.Teams[index%uint64(len(e.org.Teams))], true
	case "location.name":
		return e.org.Locations[index%uint64(len(e.org.Locations))], true
	case "department.name":
		return e.org.Departments[index%uint64(len(e.org.Departments))], true
	case "employee.email":
		id := fieldSeed(seed, entityEmployee, index, "uuid")

		return fmt.Sprintf("member-%012x@%s", id>>16, e.org.EmailDomain), true
	}

	return "", false
}

func (e *Engine) jobTitle(index uint64) string {
	department := e.org.Departments[e.teamOf(index)%uint64(len(e.org.Departments))]
	switch e.employeeRole(index) {
	case "director":
		return "Director of " + department
	case "lead":
		return department + " Lead"
	default:
		return department + " " + []string{"Analyst", "Specialist", "Coordinator", "Associate"}[index%4]
	}
}

func (e *Engine) textValue(entity, seed, key string, index uint64) string {
	if entity == entityMessagingMessages {
		return e.message(seed, index)
	}

	if entity == entitySupportReplies {
		request := fieldSeed(seed, entitySupportTickets, index, key)

		return "We are checking your request (" + businessText(entitySupportTickets, request) + ")."
	}

	return businessText(entity, fieldSeed(seed, entity, index, key))
}

func invoiceValue(generator, seed string, index uint64) string {
	price := minimumUnitPrice + fieldSeed(seed, entityInvoice, index, "price")%unitPriceRange
	qty := 1 + fieldSeed(seed, entityInvoice, index, "quantity")%maximumQuantity

	switch generator {
	case "invoice.total":
		return strconv.FormatUint(price*qty, 10)
	case "invoice.quantity":
		return strconv.FormatUint(qty, 10)
	default:
		return strconv.FormatUint(price, 10)
	}
}

func (e *Engine) managerID(index uint64) string {
	if index == 0 {
		return ""
	}

	return e.identityOf(entityEmployee, e.manager(index))
}

const (
	profileLimit     = 64 * 1024
	previewYear      = 2026
	directoryLimit   = 128
	historyLength    = 730
	secondsPerDay    = 86400
	minimumUnitPrice = 100
	unitPriceRange   = 9900
	maximumQuantity  = 20
)
