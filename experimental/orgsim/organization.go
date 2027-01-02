package orgsim

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	maxOrganizationBytes = 64 * 1024
	maxNames             = 128
	maxNameLength        = 128
	maxCount             = 1_000_000
	maxTeamSize          = 64
	maxManagementLevels  = 8
	maxParticipants      = 32
	maxHolidays          = 366
	hoursPerDay          = 24

	defaultAge       = 3 // Years between the establishment and the reference time.
	recordsPerPerson = 4
	settlingTime     = 3 * time.Hour // The longest chain of events after a creation on the same day.
)

const (
	enterpriseProfile = "enterprise"
	platformProfile   = "platform"
	commerceProfile   = "commerce"
	logisticsProfile  = "logistics"
	financialProfile  = "financial-services"

	operations = "Operations"
)

var (
	errProfile  = errors.New("unknown profile")
	errRange    = errors.New("value is out of range")
	errName     = errors.New("names must be unique, not blank and at most 128 bytes long")
	errCurrency = errors.New("currency must be three capital letters")
	errDomain   = errors.New("invalid email domain")
	errCalendar = errors.New("the calendar needs a completed workday between the establishment and the reference time")
)

var (
	domainPattern   = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,63}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Organization describes the fictional company. Zero values use the defaults of the profile. Use only fictional
// names, and a domain that you own or a reserved one.
type Organization struct {
	// Profile is enterprise, platform, commerce, logistics or financial-services. Default enterprise.
	Profile string `yaml:"profile"`
	Name    string `yaml:"name"`
	// EmailDomain defaults to the company name under .internal, which is reserved for private networks.
	EmailDomain string `yaml:"emailDomain"`
	Employees   int    `yaml:"employees"`
	Currency    string `yaml:"currency"`
	Timezone    string `yaml:"timezone"`
	// Established is a date such as 2023-01-31. Default three years before the reference time.
	Established    string         `yaml:"established"`
	Workdays       []time.Weekday `yaml:"workdays"`
	Holidays       []string       `yaml:"holidays"`
	StartHour      int            `yaml:"startHour"`
	EndHour        int            `yaml:"endHour"`
	Locations      []string       `yaml:"locations"`
	Departments    []string       `yaml:"departments"`
	Teams          []string       `yaml:"teams"`
	Workforce      Workforce      `yaml:"workforce"`
	Business       Business       `yaml:"business"`
	Communications Communications `yaml:"communications"`
}

// SizeRange holds inclusive bounds.
type SizeRange struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

// Workforce controls the reporting structure and careers.
type Workforce struct {
	TeamSize         SizeRange `yaml:"teamSize"`
	ManagementLevels int       `yaml:"managementLevels"`
	TurnoverRate     *float64  `yaml:"turnoverRate"`
	PromotionRate    *float64  `yaml:"promotionRate"`
}

// Business sets the number of records. Zero values follow the number of employees.
type Business struct {
	Customers      int `yaml:"customers"`
	Suppliers      int `yaml:"suppliers"`
	ActiveProjects int `yaml:"activeProjects"`
	// Records is the number of orders, documents, conversations and other ordinary records of each kind.
	Records int `yaml:"records"`
}

// Communications sets conversation sizes and topics.
type Communications struct {
	ParticipantCount SizeRange `yaml:"participantCount"`
	// Vocabulary is the profile that supplies the topics. Default is the company's own profile.
	Vocabulary string   `yaml:"vocabulary"`
	Topics     []string `yaml:"topics"`
}

// LoadOrganization reads one YAML or JSON document of at most 64 KiB. New validates its values.
func LoadOrganization(reader io.Reader) (Organization, error) {
	var org Organization

	err := decode(reader, maxOrganizationBytes, &org)
	if err != nil {
		return Organization{}, fmt.Errorf("load organization: %w", err)
	}

	return org, nil
}

func (o *Organization) clone() Organization {
	org := *o
	org.Workdays, org.Holidays = slices.Clone(o.Workdays), slices.Clone(o.Holidays)
	org.Locations, org.Departments = slices.Clone(o.Locations), slices.Clone(o.Departments)
	org.Teams, org.Communications.Topics = slices.Clone(o.Teams), slices.Clone(o.Communications.Topics)
	org.Workforce.TurnoverRate = cloneRate(o.Workforce.TurnoverRate)
	org.Workforce.PromotionRate = cloneRate(o.Workforce.PromotionRate)

	return org
}

func cloneRate(rate *float64) *float64 {
	if rate == nil {
		return nil
	}

	value := *rate

	return &value
}

func (s *Source) prepareCompany() error {
	org := &s.org
	if org.Name == "" {
		org.Name = companyName(newFaker(s.hash("company", 0, "name")))
	}

	org.Profile = cmp.Or(org.Profile, enterpriseProfile)

	base, known := profiles()[org.Profile]
	if !known {
		return fmt.Errorf("%q: %w", org.Profile, errProfile)
	}

	org.fill(base)
	org.fillCounts()

	err := org.validate()
	if err != nil {
		return err
	}

	return s.prepareCalendar()
}

// profiles returns the defaults of each industry.
func profiles() map[string]Organization {
	return map[string]Organization{
		enterpriseProfile: {
			Employees:   480,
			Teams:       []string{operations, "Procurement", "Systems", "Payroll"},
			Departments: []string{"Engineering", operations, "Support", "Finance", "Sales", "People"},
		},
		platformProfile: {
			Employees:   144,
			Teams:       []string{"Runtime", "Reliability", "Delivery", "Data"},
			Departments: []string{"Engineering", operations, "Support", "Reliability", "Infrastructure"},
		},
		commerceProfile: {
			Employees:   288,
			Teams:       []string{"Storefront", "Merchandising", "Returns", "Payments"},
			Departments: []string{"Engineering", operations, "Support", "Fulfillment", "Procurement"},
		},
		logisticsProfile: {
			Employees:   720,
			Teams:       []string{"Dispatch", "Fleet", "Customs", "Warehousing"},
			Departments: []string{"Fleet", "Dispatch", "Warehousing", "Finance"},
			Locations:   []string{"East Terminal", "Port District", "Inland Depot"},
			Currency:    "SGD", Timezone: "Asia/Singapore", StartHour: 6, EndHour: 20,
		},
		financialProfile: {
			Employees:   360,
			Teams:       []string{"Treasury", "Settlements", "Compliance", "Risk"},
			Departments: []string{"Finance", "Risk", operations, "Technology"},
			Locations:   []string{"Exchange Square", "North Quay"},
			Currency:    "GBP", Timezone: "Europe/London", StartHour: 9,
		},
	}
}

func (o *Organization) fill(base Organization) {
	o.Employees = cmp.Or(o.Employees, base.Employees)
	o.EmailDomain = cmp.Or(o.EmailDomain, slug(o.Name)+".internal")
	o.Currency = cmp.Or(o.Currency, base.Currency, "USD")
	o.Timezone = cmp.Or(o.Timezone, base.Timezone, "UTC")
	o.StartHour = cmp.Or(o.StartHour, base.StartHour, 8)
	o.EndHour = cmp.Or(o.EndHour, base.EndHour, 17)
	o.Teams = orList(o.Teams, base.Teams)
	o.Departments = orList(o.Departments, base.Departments)
	o.Locations = orList(orList(o.Locations, base.Locations), []string{"Harbor Point", "West Park"})
	o.Workdays = orList(o.Workdays, []time.Weekday{1, 2, 3, 4, 5})
	o.Workforce.TeamSize = cmp.Or(o.Workforce.TeamSize, SizeRange{Min: 6, Max: 6})
	o.Workforce.ManagementLevels = cmp.Or(o.Workforce.ManagementLevels, 2)
	o.Communications.ParticipantCount = cmp.Or(o.Communications.ParticipantCount, SizeRange{Min: 5, Max: 5})
	o.Communications.Vocabulary = cmp.Or(o.Communications.Vocabulary, o.Profile)
}

func (o *Organization) fillCounts() {
	const employeesPerProject, employeesPerSupplier = 6, 12

	o.Business.Customers = cmp.Or(o.Business.Customers, o.Employees)
	o.Business.Suppliers = cmp.Or(o.Business.Suppliers, 1+o.Employees/employeesPerSupplier)
	o.Business.ActiveProjects = cmp.Or(o.Business.ActiveProjects, 1+o.Employees/employeesPerProject)
	o.Business.Records = cmp.Or(o.Business.Records, min(maxCount, o.Employees*recordsPerPerson))
}

func orList[T any](values, fallback []T) []T {
	if len(values) == 0 {
		return fallback
	}

	return values
}

func (o *Organization) validate() error {
	if !currencyPattern.MatchString(o.Currency) {
		return errCurrency
	}

	if !domainPattern.MatchString(o.EmailDomain) {
		return fmt.Errorf("%q: %w", o.EmailDomain, errDomain)
	}

	if topics(o.Communications.Vocabulary) == nil {
		return fmt.Errorf("vocabulary %q: %w", o.Communications.Vocabulary, errProfile)
	}

	err := o.validateNumbers()
	if err != nil {
		return err
	}

	return o.validateNames()
}

func (o *Organization) validateNumbers() error {
	people, teams := o.Communications.ParticipantCount, o.Workforce.TeamSize

	for name, valid := range map[string]bool{
		"employees":        within(o.Employees, 1, maxCount),
		"customers":        within(o.Business.Customers, 1, maxCount),
		"suppliers":        within(o.Business.Suppliers, 1, maxCount),
		"activeProjects":   within(o.Business.ActiveProjects, 1, maxCount),
		"records":          within(o.Business.Records, 1, maxCount),
		"startHour":        within(o.StartHour, 0, o.EndHour-1),
		"endHour":          within(o.EndHour, 1, hoursPerDay),
		"holidays":         len(o.Holidays) <= maxHolidays,
		"teamSize":         within(teams.Min, 1, teams.Max) && teams.Max <= maxTeamSize,
		"managementLevels": within(o.Workforce.ManagementLevels, 1, maxManagementLevels),
		"participantCount": within(people.Min, 2, people.Max) && people.Max <= maxParticipants,
		"turnoverRate":     validRate(o.Workforce.TurnoverRate),
		"promotionRate":    validRate(o.Workforce.PromotionRate),
	} {
		if !valid {
			return fmt.Errorf("%s: %w", name, errRange)
		}
	}

	return nil
}

func within(value, low, high int) bool {
	return value >= low && value <= high
}

func validRate(rate *float64) bool {
	return rate == nil || !math.IsNaN(*rate) && *rate >= 0 && *rate <= 1
}

func (o *Organization) validateNames() error {
	if len(o.Name) > maxNameLength {
		return fmt.Errorf("company: %w", errName)
	}

	for _, names := range [][]string{o.Teams, o.Departments, o.Locations, o.Communications.Topics} {
		seen := map[string]bool{"": true}

		for _, name := range names {
			key := strings.ToLower(strings.TrimSpace(name))
			if len(name) > maxNameLength || len(names) > maxNames || seen[key] {
				return fmt.Errorf("%q: %w", name, errName)
			}

			seen[key] = true
		}
	}

	return nil
}

func (s *Source) prepareCalendar() error {
	zone, err := time.LoadLocation(s.org.Timezone)
	if err != nil {
		return fmt.Errorf("timezone: %w", err)
	}

	s.zone = zone

	err = s.prepareDays()
	if err != nil {
		return err
	}

	date := cmp.Or(s.org.Established, s.reference.AddDate(-defaultAge, 0, 0).Format(time.DateOnly))

	s.established, err = time.ParseInLocation(time.DateOnly, date, zone)
	if err != nil {
		return fmt.Errorf("established: %w", err)
	}

	return s.open()
}

func (s *Source) prepareDays() error {
	s.holidays = map[string]bool{}

	for _, date := range s.org.Holidays {
		_, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return fmt.Errorf("holiday: %w", err)
		}

		s.holidays[date] = true
	}

	for _, day := range s.org.Workdays {
		if day < time.Sunday || day > time.Saturday {
			return fmt.Errorf("workday: %w", errRange)
		}
	}

	return nil
}

// open finds the first completed workday. A company without one has no valid time for any record.
func (s *Source) open() error {
	for day := s.established; day.Before(s.reference); day = day.AddDate(0, 0, 1) {
		if !s.workingDay(day) {
			continue
		}

		if s.hourOf(day, s.org.EndHour).Add(settlingTime).After(s.reference) {
			break
		}

		s.opening = s.hourOf(day, s.org.StartHour).UTC()

		return nil
	}

	return errCalendar
}

func (s *Source) hourOf(day time.Time, hour int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, s.zone)
}

func (s *Source) workingDay(day time.Time) bool {
	return slices.Contains(s.org.Workdays, day.Weekday()) && !s.holidays[day.Format(time.DateOnly)]
}

// topics returns nil for an unknown profile.
func topics(profile string) []string {
	return map[string][]string{
		enterpriseProfile: {
			"handover notes", "weekly report", "staffing plan", "budget draft", "review summary", "updated schedule",
		},
		platformProfile:  {"rollout checklist", "incident review", "release notes", "migration plan"},
		commerceProfile:  {"returns report", "stock update", "delivery estimate", "order backlog"},
		logisticsProfile: {"dispatch schedule", "fleet review", "warehouse report", "route change"},
		financialProfile: {"settlement report", "risk review", "audit schedule", "payment reconciliation"},
	}[profile]
}

// counts returns the size of each collection that does not follow from a group. Other kinds have Business.Records.
func (o *Organization) counts(teams uint64) map[string]uint64 {
	const services, sitesPerLocation, recordsPerProduct = 24, 2, 8

	staff, projects := nonnegative(o.Employees), nonnegative(o.Business.ActiveProjects)
	customers := nonnegative(o.Business.Customers)
	sites := nonnegative(len(o.Locations) * sitesPerLocation)
	counts := map[string]uint64{
		entityOrganization: 1, entityDepartment: nonnegative(len(o.Departments)), entityTeam: teams,
		entityProject: projects, entityRepository: projects * repositoriesPerProject,
		entityProduct: 1 + nonnegative(o.Business.Records)/recordsPerProduct,
		"supplier":    nonnegative(o.Business.Suppliers),
	}

	maps.Copy(counts, same(staff, []string{
		entityEmployee, entityReview, entityBenefit, "devices_devices", "devices_sensors",
	}))
	maps.Copy(counts, same(services, []string{
		entityService, "configuration_configuration", "observability_dashboards",
	}))
	maps.Copy(counts, same(sites, []string{
		"infrastructure_regions", "inventory_depots", "knowledge_categories", "notifications_topics",
		entitySupportQueue, "warehouses_warehouses",
	}))
	maps.Copy(counts, same(projects, []string{
		entityWorkspace, entityBoard, entityTask, entityMilestone, entityIssue,
	}))
	maps.Copy(counts, same(customers, []string{
		entityCustomer, entityContract, "billing_cycles", "billing_plans", "billing_subscriptions", "crm_leads",
		"crm_opportunities", "marketplace_shops",
	}))

	return counts
}

func same(size uint64, entities []string) map[string]uint64 {
	counts := make(map[string]uint64, len(entities))
	for _, entity := range entities {
		counts[entity] = size
	}

	return counts
}

func nonnegative(number int) uint64 {
	return uint64(max(0, number))
}
