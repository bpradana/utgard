package utgard

import (
	"bytes"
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
	StartHour      int            `json:"startHour" yaml:"startHour"`
	EndHour        int            `json:"endHour" yaml:"endHour"`
	Established    string         `json:"established"`
	Name           string         `json:"name"`
	EmailDomain    string         `yaml:"emailDomain" json:"emailDomain"`
	Currency       string         `json:"currency"`
	Timezone       string         `json:"timezone"`
	Teams          []string       `json:"teams"`
	Locations      []string       `json:"locations"`
	Workdays       []time.Weekday `json:"workdays"`
	Departments    []string       `json:"departments"`
}

type worldConfig struct {
	org         Organization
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
func WithOrganization(o Organization) Option {
	return func(e *Engine) {
		e.org = o
		e.org.cloneSettings()
		e.org.Holidays = slices.Clone(o.Holidays)
		e.org.Teams = slices.Clone(o.Teams)
		e.org.Locations = slices.Clone(o.Locations)
		e.org.Workdays = slices.Clone(o.Workdays)

		e.org.Departments = slices.Clone(o.Departments)
		if o.EmailDomain != "" {
			WithEmailDomain(o.EmailDomain)(e)
		}
	}
}

// WithOrganizationFS loads one trusted YAML or JSON profile at engine construction.
func WithOrganizationFS(files fs.FS, path string) Option {
	return func(e *Engine) {
		var o Organization

		e.orgErr = readProfile(files, path, &o)
		if e.orgErr == nil {
			WithOrganization(o)(e)
		}
	}
}

func readProfile(files fs.FS, path string, o *Organization) error {
	f, err := files.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil {
		return err
	}

	if len(data) > 65536 {
		return fmt.Errorf("organization exceeds 64 KiB")
	}

	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)

	if err = d.Decode(o); err != nil {
		return err
	}

	if !errors.Is(d.Decode(new(any)), io.EOF) {
		return fmt.Errorf("expected a single organization")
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
	o := e.org
	o.cloneSettings()
	o.Holidays = slices.Clone(o.Holidays)
	o.Teams = slices.Clone(o.Teams)
	o.Locations = slices.Clone(o.Locations)
	o.Workdays = slices.Clone(o.Workdays)
	o.Departments = slices.Clone(o.Departments)

	return o
}

var worldGenerators = []string{"employee.title", "business.text", "office.name", "business.unit", "employee.role", "employee.manager", "business.partner", "team.name", "location.name", "organization.name", "organization.currency", "organization.timezone", "department.name", "employee.email", "invoice.total", "invoice.quantity", "invoice.unit_price"}

func (e *Engine) initWorld() error {
	if e.orgErr != nil {
		return e.orgErr
	}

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
		e.worldSeed = enc.EncodeToString(sign(e.secret, "organization/"+e.previewSeed))
	}

	o := &e.org
	if err := e.initProfile(); err != nil {
		return err
	}

	if o.Name == "" {
		o.Name = e.generators["faker.company"](fieldSeed(e.worldSeed, "company", 0, "name"))
	}

	if o.Currency == "" {
		o.Currency = "USD"
	}

	if o.Timezone == "" {
		o.Timezone = "UTC"
	}

	zone, err := time.LoadLocation(o.Timezone)
	if err != nil {
		return err
	}

	e.zone = zone

	if o.Established == "" {
		o.Established = "2023-01-01"
		if e.reference.Year() < 2026 {
			o.Established = e.reference.AddDate(-3, 0, 0).Format(time.DateOnly)
		}
	}

	e.established, err = time.ParseInLocation(time.DateOnly, o.Established, zone)
	if err != nil || e.established.After(e.reference) {
		return fmt.Errorf("invalid establishment date or date after reference")
	}

	if len(o.Locations) == 0 {
		o.Locations = []string{"Harbor Point", "West Park"}
	}

	if len(o.Workdays) == 0 {
		o.Workdays = []time.Weekday{1, 2, 3, 4, 5}
	}

	for _, day := range o.Workdays {
		if day < 0 || day > 6 {
			return fmt.Errorf("invalid working day")
		}
	}

	first := e.established
	for !e.workingDay(first) {
		first = first.AddDate(0, 0, 1)
	}

	e.opening = time.Date(first.Year(), first.Month(), first.Day(), o.StartHour, 0, 0, 0, e.zone).UTC()
	if time.Date(first.Year(), first.Month(), first.Day(), o.EndHour, 0, 0, 0, e.zone).Add(3 * time.Hour).After(e.reference) {
		return fmt.Errorf("calendar needs a completed workday before the reference time")
	}

	for _, names := range [][]string{o.Teams, o.Locations} {
		if len(names) > 128 {
			return fmt.Errorf("too many profile entries")
		}

		for _, name := range names {
			if strings.TrimSpace(name) == "" || len(name) > 128 {
				return fmt.Errorf("invalid profile name")
			}
		}
	}

	if len(o.Currency) != 3 || strings.Trim(o.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" || len(o.Name) > 128 {
		return fmt.Errorf("invalid organization currency or name")
	}

	o.EmailDomain = e.domain
	if o.EmailDomain == "" {
		o.EmailDomain = "example.invalid"
	}

	if len(o.Departments) == 0 {
		o.Departments = []string{"Engineering", "Operations", "Support"}

		switch e.preset {
		case "enterprise", "all":
			o.Departments = append(o.Departments, "Finance", "Sales", "People")
		case "commerce":
			o.Departments = append(o.Departments, "Fulfillment", "Procurement")
		case "platform":
			o.Departments = append(o.Departments, "Reliability", "Infrastructure")
		}
	}

	if len(o.Departments) > 128 {
		return fmt.Errorf("too many departments")
	}

	for _, d := range o.Departments {
		if strings.TrimSpace(d) == "" || len(d) > 128 {
			return fmt.Errorf("invalid department")
		}
	}

	if err := o.resolveSettings(); err != nil {
		return err
	}

	e.groups = map[string]map[string]uint64{}
	for n, p := range e.catalog {
		for k, r := range p.Spec.Resources {
			if r.Entity != "" && !nameRE.MatchString(r.Entity) || len(r.Related) > 16 {
				return fmt.Errorf("%s.%s: invalid entity or relation count", n, k)
			}

			for parent, size := range r.Groups {
				if size == 0 || size > 1000 || !nameRE.MatchString(parent) || r.Entity == "" || parent == r.Entity {
					return fmt.Errorf("%s.%s: invalid entity group", n, k)
				}

				if e.groups[r.Entity] == nil {
					e.groups[r.Entity] = map[string]uint64{}
				}

				if e.groups[parent][r.Entity] != 0 || e.groups[r.Entity][parent] != 0 && e.groups[r.Entity][parent] != size {
					return fmt.Errorf("conflicting groups for %s", r.Entity)
				}

				e.groups[r.Entity][parent] = size
			}

			for _, f := range r.Fields {
				if f.Entity != "" && !nameRE.MatchString(f.Entity) {
					return fmt.Errorf("%s.%s: invalid field entity", n, k)
				}
			}

			for _, status := range r.Dated {
				if !nameRE.MatchString(status) || !slices.Contains(r.Fields["status"].Values, status) || r.Fields["created_at"].Generator != "timestamp" {
					return fmt.Errorf("%s.%s: invalid dated status %q", n, k, status)
				}
			}

			for _, target := range r.Related {
				pack, res, _ := strings.Cut(target, ".")
				if _, ok := e.catalog[pack].Spec.Resources[res]; !ok {
					return fmt.Errorf("%s.%s: unknown destination %q", n, k, target)
				}
			}
		}
	}

	return nil
}

func fieldSeed(seed, entity string, index uint64, key string) uint64 {
	// Build the hash input on the stack for typical entity and field names.
	var buf [160]byte

	b := append(buf[:0], seed...)
	b = append(b, '/')
	b = append(b, entity...)
	b = append(b, '/')
	b = strconv.AppendUint(b, index, 10)
	b = append(b, '/')
	b = append(b, key...)
	h := sha256.Sum256(b)

	return binary.BigEndian.Uint64(h[:])
}

func timestamp(x uint64) string { return createdAt(time.Now().Unix(), x) }

func createdAt(at int64, x uint64) string {
	return time.Unix(at-86400-int64(x%(730*86400)), 0).UTC().Format(time.RFC3339)
}

func (e *Engine) fields(s state) map[string]string {
	r := e.catalog[s.N].Spec.Resources[s.R]

	if persistentEntity(r.Entity) {
		s.Day = 0
		s.Page = e.entityIndex(r.Entity, r.Entity, s.Page)
	}

	fields := make(map[string]string, len(r.Fields))
	for k, f := range r.Fields {
		fields[k] = f.Prefix + e.fieldValue(s, r.Entity, k, f)
	}

	e.lifecycle(s, r, fields)

	return fields
}

func (e *Engine) related(s state) (state, bool) {
	var result state

	for _, target := range e.catalog[s.N].Spec.Resources[s.R].Related {
		n, r, _ := strings.Cut(target, ".")
		if !e.enabled[n] {
			continue
		}

		if result.N == "" || n == s.Prefer {
			result = s
			result.N = n
			result.R = r
			result.Page = e.recordIndex(s, e.catalog[s.N].Spec.Resources[s.R].Entity, e.catalog[n].Spec.Resources[r].Entity)
		}

		if n == s.Prefer {
			break
		}
	}

	return result, result.N != ""
}

func (e *Engine) fieldValue(s state, resourceEntity, k string, f Field) string {
	entity := f.Entity
	if entity == "" {
		entity = resourceEntity
	}

	seed, key, index := e.worldSeed, f.Generator, e.recordIndex(s, resourceEntity, entity)
	if entity == "" {
		seed, entity, key = s.Seed, s.N+"/"+s.R, k
	} else {
		if entity == "organization" {
			index = 0
		}

		if entity == "department" {
			index %= uint64(len(e.org.Departments))
		}

		if f.Generator == "enum" || f.Generator == "timestamp" {
			key = k
		}
	}

	if s.Day != 0 && !persistentEntity(entity) {
		seed += "/" + strconv.FormatInt(s.Day, 10)
	}

	switch f.Generator {
	case "enum":
		return f.Values[fieldSeed(seed, entity, index, key)%uint64(len(f.Values))]
	case "office.name":
		return e.org.Locations[e.teamOf(index)%uint64(len(e.org.Locations))]
	case "business.unit":
		return e.org.Name + " " + e.org.Locations[index%uint64(len(e.org.Locations))]
	case "business.partner":
		return e.org.Profile + " " + e.generators["faker.company"](fieldSeed(seed, entity, index, "partner"))
	case "employee.title":
		department := e.org.Departments[e.teamOf(index)%uint64(len(e.org.Departments))]
		switch e.employeeRole(index) {
		case "director":
			return "Director of " + department
		case "lead":
			return department + " Lead"
		default:
			return department + " " + []string{"Analyst", "Specialist", "Coordinator", "Associate"}[index%4]
		}
	case "business.text":
		if entity == "messaging_messages" {
			return e.message(seed, index)
		}

		if entity == "support_replies" {
			return "We are checking your request (" + businessText("support_tickets", fieldSeed(seed, "support_tickets", index, key)) + ")."
		}

		return businessText(entity, fieldSeed(seed, entity, index, key))
	case "employee.role":
		return e.employeeRole(index)
	case "employee.manager":
		if index == 0 {
			return ""
		}

		return e.identityOf("employee", e.manager(index))
	case "team.name":
		return e.org.Teams[index%uint64(len(e.org.Teams))]
	case "location.name":
		return e.org.Locations[index%uint64(len(e.org.Locations))]
	case "organization.name":
		return e.org.Name
	case "organization.currency":
		return e.org.Currency
	case "organization.timezone":
		return e.org.Timezone
	case "department.name":
		return e.org.Departments[index%uint64(len(e.org.Departments))]
	case "employee.email":
		id := fieldSeed(seed, "employee", index, "uuid")
		return fmt.Sprintf("member-%012x@%s", id>>16, e.org.EmailDomain)
	case "invoice.total", "invoice.quantity", "invoice.unit_price":
		price := 100 + fieldSeed(seed, "invoice", index, "price")%9900
		qty := 1 + fieldSeed(seed, "invoice", index, "quantity")%20

		return fmt.Sprint(map[string]uint64{"invoice.total": qty * price, "invoice.quantity": qty, "invoice.unit_price": price}[f.Generator])
	case "timestamp":
		if !e.customTime {
			return e.creation(s, entity, index).Format(time.RFC3339)
		}
	}

	return e.generators[f.Generator](fieldSeed(seed, entity, index, key))
}
