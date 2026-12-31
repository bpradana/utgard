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
	Name        string   `json:"name"`
	EmailDomain string   `yaml:"emailDomain" json:"emailDomain"`
	Currency    string   `json:"currency"`
	Timezone    string   `json:"timezone"`
	Departments []string `json:"departments"`
}

type worldConfig struct {
	org        Organization
	worldSeed  string
	reference  time.Time
	customTime bool
	orgErr     error
}

// WithOrganization sets a partial tenant profile.
func WithOrganization(o Organization) Option {
	return func(e *Engine) {
		e.org = o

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

// WithReferenceTime fixes the synthetic timeline independently of real link expiry.
func WithReferenceTime(t time.Time) Option { return func(e *Engine) { e.reference = t.UTC() } }

// Organization returns a copy of the resolved profile.
func (e *Engine) Organization() Organization {
	o := e.org
	o.Departments = slices.Clone(o.Departments)

	return o
}

var worldGenerators = []string{"organization.name", "organization.currency", "organization.timezone", "department.name", "employee.email", "invoice.total", "invoice.quantity", "invoice.unit_price"}

func (e *Engine) initWorld() error {
	if e.orgErr != nil {
		return e.orgErr
	}

	if e.reference.IsZero() {
		e.reference = time.Now().UTC().Truncate(24 * time.Hour)
		if e.previewSeed != "" {
			e.reference = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		}
	}

	if e.worldSeed == "" {
		e.worldSeed = enc.EncodeToString(sign(e.secret, "organization/"+e.previewSeed))
	}

	o := &e.org
	if o.Name == "" {
		o.Name = e.generators["faker.company"](fieldSeed(e.worldSeed, "company", 0, "name"))
	}

	if o.Currency == "" {
		o.Currency = "USD"
	}

	if o.Timezone == "" {
		o.Timezone = "UTC"
	}

	if _, err := time.LoadLocation(o.Timezone); err != nil {
		return err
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

	for n, p := range e.catalog {
		for k, r := range p.Spec.Resources {
			if r.Entity != "" && !nameRE.MatchString(r.Entity) || len(r.Related) > 16 || len(r.Related) > 0 && len(r.Relations) >= 3 {
				return fmt.Errorf("%s.%s: invalid entity or relation count", n, k)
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

	fields := make(map[string]string, len(r.Fields))
	for k, f := range r.Fields {
		fields[k] = f.Prefix + e.fieldValue(s, r.Entity, k, f)
	}

	if status := fields["status"]; slices.Contains(r.Dated, status) {
		if t, err := time.Parse(time.RFC3339, fields["created_at"]); err == nil && t.Unix() < s.At {
			age := s.At - t.Unix()
			percentage := int64(10 + fieldSeed(e.worldSeed, r.Entity, s.Page, "elapsed")%81)
			fields[status+"_at"] = time.Unix(t.Unix()+age*percentage/100, 0).UTC().Format(time.RFC3339)
		}
	}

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

	seed, key, index := e.worldSeed, f.Generator, s.Page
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

	switch f.Generator {
	case "enum":
		return f.Values[fieldSeed(seed, entity, index, key)%uint64(len(f.Values))]
	case "organization.name":
		return e.org.Name
	case "organization.currency":
		return e.org.Currency
	case "organization.timezone":
		return e.org.Timezone
	case "department.name":
		return e.org.Departments[index%uint64(len(e.org.Departments))]
	case "employee.email":
		id := fieldSeed(e.worldSeed, "employee", index, "uuid")
		return fmt.Sprintf("member-%012x@%s", id>>16, e.org.EmailDomain)
	case "invoice.total", "invoice.quantity", "invoice.unit_price":
		price := 100 + fieldSeed(e.worldSeed, "invoice", index, "price")%9900
		qty := 1 + fieldSeed(e.worldSeed, "invoice", index, "quantity")%20

		return fmt.Sprint(map[string]uint64{"invoice.total": qty * price, "invoice.quantity": qty, "invoice.unit_price": price}[f.Generator])
	case "timestamp":
		if !e.customTime {
			return createdAt(s.At, fieldSeed(seed, entity, index, key))
		}
	}

	return e.generators[f.Generator](fieldSeed(seed, entity, index, key))
}
