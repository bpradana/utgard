package utgard

import (
	"cmp"
	"fmt"
	"time"
)

// WithOrganizationProfile selects industry defaults independently of route selection.
func WithOrganizationProfile(profile string) Option {
	return func(e *Engine) { e.profile = profile }
}

func (e *Engine) initProfile() error {
	org := &e.org

	fallback := enterpriseProfile
	if e.preset == platformProfile || e.preset == commerceProfile {
		fallback = e.preset
	}

	org.Profile = cmp.Or(e.profile, org.Profile, fallback)

	err := org.industry()
	if err != nil {
		return err
	}

	return e.profileCalendar()
}

func (org *Organization) industry() error {
	var (
		teams []string
		size  int
	)

	switch org.Profile {
	case enterpriseProfile:
		teams = []string{"Operations", "Procurement", "Systems", "Payroll"}
		size = 480
	case platformProfile:
		teams = []string{"Runtime", "Reliability", "Delivery", "Data"}
		size = 144
	case commerceProfile:
		teams = []string{"Storefront", "Merchandising", "Returns", "Payments"}
		size = 288
	case "logistics":
		teams = []string{"Dispatch", "Fleet", "Customs", "Warehousing"}
		size = 720
	case "financial-services":
		teams = []string{"Treasury", "Settlements", "Compliance", "Risk"}
		size = 360
	default:
		return configError(fmt.Sprintf("unknown business profile %q", org.Profile))
	}

	if len(org.Teams) == 0 {
		org.Teams = teams
	}

	org.Employees = cmp.Or(org.Employees, size)

	return nil
}

func (org *Organization) industryDefaults() {
	if org.Profile == "financial-services" {
		if len(org.Locations) == 0 {
			org.Locations = []string{"Exchange Square", "North Quay"}
		}

		if len(org.Departments) == 0 {
			org.Departments = []string{"Finance", "Risk", "Operations", "Technology"}
		}

		org.Currency = cmp.Or(org.Currency, "GBP")

		org.Timezone = cmp.Or(org.Timezone, "Europe/London")

		org.StartHour = cmp.Or(org.StartHour, 9)
	}

	org.logisticsDefaults()
}

func (org *Organization) logisticsDefaults() {
	if org.Profile == "logistics" {
		if len(org.Locations) == 0 {
			org.Locations = []string{"East Terminal", "Port District", "Inland Depot"}
		}

		if len(org.Departments) == 0 {
			org.Departments = []string{"Fleet", "Dispatch", "Warehousing", "Finance"}
		}

		org.Currency = cmp.Or(org.Currency, "SGD")

		org.Timezone = cmp.Or(org.Timezone, "Asia/Singapore")

		org.StartHour = cmp.Or(org.StartHour, 6)
		org.EndHour = cmp.Or(org.EndHour, 20)
	}
}

func (e *Engine) profileCalendar() error {
	org := &e.org
	org.industryDefaults()

	org.StartHour = cmp.Or(org.StartHour, 8)

	org.EndHour = cmp.Or(org.EndHour, 17)
	if org.Employees < 1 ||
		org.Employees > 1000000 ||
		org.StartHour < 0 ||
		org.EndHour > 24 ||
		org.StartHour >= org.EndHour ||
		len(org.Holidays) > 366 {
		return configError("invalid workforce or business calendar")
	}

	return e.initHolidays()
}

func (e *Engine) initHolidays() error {
	org := &e.org
	e.holidays = map[string]bool{}

	for _, date := range org.Holidays {
		_, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return fmt.Errorf("holiday: %w", err)
		}

		e.holidays[date] = true
	}

	return nil
}

func persistentEntity(entity string) bool {
	switch entity {
	case entityEmployee,
		entityOrganization,
		entityDepartment,
		entityOrganizationsTeams,
		"customer",
		entityProject,
		"repository",
		"service",
		"supplier",
		"contract",
		"marketplace_products":
		return true
	}

	return false
}

// Project the same memberships and business facts wherever an entity appears.
func (e *Engine) businessFields(s state, entity string, out map[string]any) {
	index := s.Page

	switch entity {
	case entityEmployee:
		e.employeeFields(s, out)
	case entityOrganizationsTeams:
		out["members"] = e.teamMembers(index)
	case entityMessagingConversations, entityMessagingMessages, "messaging_attachments", "email_threads":
		out["participants"] = e.conversationMembers(entity, index)
	case entityBuild:
		out["committed_at"] = e.creation(s, entity, index).Add(-time.Duration(1+index%37) * time.Minute).Format(time.RFC3339)
	case entityProject:
		index = e.entityIndex(entity, entity, index)
		out["repositories"] = []string{e.identityOf("repository", index*2), e.identityOf("repository", index*2+1)}
	case entityInvoice:
		item := e.values(state{N: "invoicing", R: "items", Page: index, Day: s.Day, At: s.At})
		out["items"] = []any{map[string]any{"quantity": item["quantity"], "unit_price": item["unit_price"]}}
	}
}

func (e *Engine) identityOf(entity string, index uint64) string {
	return e.generators["uuid"](fieldSeed(e.worldSeed, entity, index, "uuid"))
}

func (e *Engine) employeeFields(s state, out map[string]any) {
	index := s.Page
	staff := nonnegative(e.org.Employees)
	index %= staff
	out["access_groups"] = []string{"staff", e.employeeRole(index)}

	created := e.creation(s, entityEmployee, index)
	if e.employeeRole(index) == roleMember && out["status"] == statusEmployed {
		transfer := created.AddDate(0, 6, int(index%30))
		if index%3 == 1 && transfer.Unix() <= s.At && len(e.org.Locations) > 1 {
			out["transferred_at"] = transfer.Format(time.RFC3339)
			out["previous_office"] = e.org.Locations[(e.teamOf(index)+1)%uint64(len(e.org.Locations))]
		}

		promotion := created.AddDate(1, 0, int(index%90))

		if promotion.Unix() <= s.At && e.promoted(index) {
			out["promoted_at"] = promotion.Format(time.RFC3339)
		}
	}
}

func (e *Engine) promoted(index uint64) bool {
	rate := e.org.Workforce.PromotionRate

	return rate == nil || float64(fieldSeed(e.worldSeed, entityEmployee, index, "promotion")%1000000) < *rate*1000000
}

func (e *Engine) teamMembers(index uint64) []string {
	staff := nonnegative(e.org.Employees)

	members := []string{}
	for j := e.teamStart(index); j < e.teamStart(index+1) && j < staff; j++ {
		members = append(members, e.identityOf(entityEmployee, j))
	}

	return members
}

func (e *Engine) conversationMembers(entity string, index uint64) []string {
	conversation := e.entityIndex(entity, entityMessagingConversations, index)

	members := make([]string, 0, e.participantCount(conversation))
	for j := range e.participantCount(conversation) {
		members = append(members, e.identityOf(entityEmployee, e.participant(conversation, j)))
	}

	return members
}
