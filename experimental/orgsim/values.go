package orgsim

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"github.com/brianvoe/gofakeit/v7"
)

const (
	generatorEmail     = "faker.email"
	generatorEnum      = "enum"
	generatorManager   = "employee.manager"
	generatorPrice     = "invoice.unit_price"
	generatorQuantity  = "invoice.quantity"
	generatorText      = "business.text"
	generatorTimestamp = "timestamp"
	generatorTotal     = "invoice.total"
	generatorUUID      = "uuid"

	minimumPrice    = 100
	priceRange      = 9900
	maximumQuantity = 20
	referenceShift  = 16
)

// row holds the values of a record by field name.
type row map[string]any

func (r row) time(name string) time.Time {
	value, ok := r[name].(time.Time)
	if !ok {
		return time.Time{}
	}

	return value
}

func (r row) status() string {
	value, ok := r["status"].(string)
	if !ok {
		return ""
	}

	return value
}

func (r row) contains(name string, value any) bool {
	values, ok := r[name].([]any)

	return ok && slices.Contains(values, value)
}

// hash is the only source of randomness, so every replica generates the same records.
func (s *Source) hash(entity string, index uint64, key string) uint64 {
	var buffer [192]byte

	input := append(buffer[:0], s.seed...)
	input = append(input, '/')
	input = append(input, entity...)
	input = append(input, '/')
	input = strconv.AppendUint(input, index, 10)
	input = append(input, '/')
	input = append(input, key...)
	sum := sha256.Sum256(input)

	return binary.BigEndian.Uint64(sum[:])
}

func pick[T any](values []T, number uint64) T {
	return values[number%uint64(len(values))]
}

// values generates a record as it is at a given time.
func (s *Source) values(entity string, index uint64, now time.Time) row {
	description := s.kinds[entity]
	values := make(row, len(description.fields)+len(description.dated))

	for name, item := range description.fields {
		values[name] = s.value(name, item, s.recordIndex(entity, item.Entity, index))
	}

	s.applyLifecycle(entity, index, now, values)
	s.addBusinessFields(entity, index, now, values)

	return values
}

// value returns the same value for an entity, index and generator in every kind that shows it.
func (s *Source) value(name string, item column, index uint64) any {
	switch item.Generator {
	case generatorUUID:
		return ref(item.Entity, index)
	case generatorManager:
		return s.managerRef(index)
	case generatorTimestamp:
		return s.creation(item.Entity, index)
	case generatorTotal, generatorQuantity, generatorPrice:
		return s.amount(item.Generator, index)
	case generatorEnum:
		return item.withPrefix(pick(item.choices, s.hash(item.Entity, index, name)))
	default:
		return item.Prefix + s.text(item.Generator, item.Entity, index)
	}
}

func (c column) withPrefix(choice any) any {
	text, ok := choice.(string)
	if !ok || c.Prefix == "" {
		return choice
	}

	return c.Prefix + text
}

func (s *Source) amount(generator string, index uint64) int {
	price := minimumPrice + int(s.hash(entityInvoice, index, "price")%priceRange)
	quantity := 1 + int(s.hash(entityInvoice, index, "quantity")%maximumQuantity)

	switch generator {
	case generatorPrice:
		return price
	case generatorQuantity:
		return quantity
	default:
		return price * quantity
	}
}

// texts returns the generators that describe the company instead of picking a random value.
func texts() map[string]func(s *Source, entity string, index uint64) string {
	return map[string]func(*Source, string, uint64) string{
		"reference": func(s *Source, entity string, index uint64) string {
			return fmt.Sprintf("%012x", s.hash(entity, index, "reference")>>referenceShift)
		},
		generatorText: (*Source).businessText,
		"business.partner": func(s *Source, entity string, index uint64) string {
			return companyName(newFaker(s.hash(entity, index, "partner")))
		},
		"business.unit": func(s *Source, _ string, index uint64) string {
			return s.org.Name + " " + pick(s.org.Locations, index)
		},
		"department.name":       func(s *Source, _ string, index uint64) string { return pick(s.org.Departments, index) },
		"employee.email":        func(s *Source, _ string, index uint64) string { return s.email(entityEmployee, index) },
		"employee.role":         func(s *Source, _ string, index uint64) string { return s.employeeRole(index) },
		"employee.title":        func(s *Source, _ string, index uint64) string { return s.jobTitle(index) },
		"faker.name":            (*Source).personName,
		generatorEmail:          (*Source).email,
		"location.name":         func(s *Source, _ string, index uint64) string { return pick(s.org.Locations, index) },
		"office.name":           func(s *Source, _ string, index uint64) string { return s.office(index) },
		"organization.currency": func(s *Source, _ string, _ uint64) string { return s.org.Currency },
		"organization.name":     func(s *Source, _ string, _ uint64) string { return s.org.Name },
		"organization.timezone": func(s *Source, _ string, _ uint64) string { return s.org.Timezone },
		"team.name":             func(s *Source, _ string, index uint64) string { return pick(s.org.Teams, index) },
	}
}

func (s *Source) text(generator, entity string, index uint64) string {
	describe, ok := companyTexts[generator]
	if ok {
		return describe(s, entity, index)
	}

	return fakerTexts[generator](newFaker(s.hash(entity, index, generator)))
}

// Both tables are read-only. Building them for every field would dominate the cost of a record.
//
//nolint:gochecknoglobals // See above.
var (
	companyTexts = texts()
	fakerTexts   = fakers()
)

// generators returns every generator that a scenario can use, in order.
func generators() []string {
	names := []string{
		generatorEnum, generatorManager, generatorPrice, generatorQuantity, generatorTimestamp, generatorTotal,
		generatorUUID,
	}
	names = slices.AppendSeq(names, maps.Keys(companyTexts))
	names = slices.AppendSeq(names, maps.Keys(fakerTexts))
	slices.Sort(names)

	return names
}

// fakers returns reviewed generators with short results and no contact details.
func fakers() map[string]func(*gofakeit.Faker) string {
	return map[string]func(*gofakeit.Faker) string{
		"faker.first_name":       (*gofakeit.Faker).FirstName,
		"faker.last_name":        (*gofakeit.Faker).LastName,
		"faker.username":         (*gofakeit.Faker).Username,
		"faker.company":          companyName,
		"faker.job_title":        (*gofakeit.Faker).JobTitle,
		"faker.city":             (*gofakeit.Faker).City,
		"faker.country":          (*gofakeit.Faker).Country,
		"faker.language":         (*gofakeit.Faker).Language,
		"faker.time_zone":        (*gofakeit.Faker).TimeZone,
		"faker.currency":         (*gofakeit.Faker).CurrencyShort,
		"faker.product_name":     (*gofakeit.Faker).ProductName,
		"faker.product_category": (*gofakeit.Faker).ProductCategory,
		"faker.material":         (*gofakeit.Faker).ProductMaterial,
		"faker.color":            (*gofakeit.Faker).Color,
		"faker.book_title":       (*gofakeit.Faker).BookTitle,
		"faker.book_genre":       (*gofakeit.Faker).BookGenre,
		"faker.app_name":         (*gofakeit.Faker).AppName,
		"faker.app_version":      (*gofakeit.Faker).AppVersion,
		"faker.file_extension":   (*gofakeit.Faker).FileExtension,
		"faker.mime_type":        (*gofakeit.Faker).FileMimeType,
		"faker.word":             (*gofakeit.Faker).Word,
		"faker.sentence":         func(f *gofakeit.Faker) string { return sentence(f.Uint64()) },
	}
}

// newFaker gives an explicit source, because seed 0 would otherwise use entropy.
func newFaker(seed uint64) *gofakeit.Faker {
	return gofakeit.NewFaker(rand.NewPCG(seed, seed), false)
}

func companyName(faker *gofakeit.Faker) string {
	return faker.LastName() + " & " + faker.LastName()
}

func (s *Source) office(employee uint64) string {
	return pick(s.org.Locations, s.teamOf(employee))
}

// addBusinessFields adds lists and facts that follow from other records.
func (s *Source) addBusinessFields(entity string, index uint64, now time.Time, values row) {
	switch entity {
	case entityEmployee:
		s.addCareer(index, now, values)
	case entityTeam:
		values["members"] = s.teamMembers(index)
	case entityConversation, entityMessage, entityAttachment, entityThread:
		values["participants"] = s.participants(s.entityIndex(entity, entityConversation, index))
	case entityBuild:
		values["committed_at"] = s.creation(entity, index).Add(-time.Duration(1+index%maxCommitMinutes) * time.Minute)
	case entityProject:
		first := index * repositoriesPerProject
		values["repositories"] = []any{ref(entityRepository, first), ref(entityRepository, first+1)}
	case entityInvoice:
		values["item_ids"] = []any{ref(entityInvoiceItem, index)}
	}
}

func (s *Source) addCareer(index uint64, now time.Time, values row) {
	const monthsToTransfer, transferEvery, transferDays, promotionDays = 6, 3, 30, 90

	role := s.employeeRole(index)
	values["access_groups"] = []any{"staff", role}

	if role != roleMember || values["status"] != statusEmployed {
		return
	}

	created := s.creation(entityEmployee, index)
	transferred := created.AddDate(0, monthsToTransfer, int(index%transferDays))

	if index%transferEvery == 1 && len(s.org.Locations) > 1 && !transferred.After(now) {
		values["transferred_at"] = transferred
		values["previous_office"] = pick(s.org.Locations, s.teamOf(index)+1)
	}

	promoted := created.AddDate(1, 0, int(index%promotionDays))
	if s.promoted(index) && !promoted.After(now) {
		values["promoted_at"] = promoted
	}
}
