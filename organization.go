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
	o := &e.org

	fallback := "enterprise"
	if e.preset == "platform" || e.preset == "commerce" {
		fallback = e.preset
	}

	o.Profile = cmp.Or(e.profile, o.Profile, fallback)

	var (
		teams []string
		size  int
	)

	switch o.Profile {
	case "enterprise":
		teams = []string{"Operations", "Procurement", "Systems", "Payroll"}
		size = 480
	case "platform":
		teams = []string{"Runtime", "Reliability", "Delivery", "Data"}
		size = 144
	case "commerce":
		teams = []string{"Storefront", "Merchandising", "Returns", "Payments"}
		size = 288
	case "logistics":
		teams = []string{"Dispatch", "Fleet", "Customs", "Warehousing"}
		size = 720
	case "financial-services":
		teams = []string{"Treasury", "Settlements", "Compliance", "Risk"}
		size = 360
	default:
		return fmt.Errorf("unknown business profile %q", o.Profile)
	}

	if o.Profile == "financial-services" {
		if len(o.Locations) == 0 {
			o.Locations = []string{"Exchange Square", "North Quay"}
		}

		if len(o.Departments) == 0 {
			o.Departments = []string{"Finance", "Risk", "Operations", "Technology"}
		}

		if o.Currency == "" {
			o.Currency = "GBP"
		}

		if o.Timezone == "" {
			o.Timezone = "Europe/London"
		}

		o.StartHour = cmp.Or(o.StartHour, 9)
	}

	if o.Profile == "logistics" {
		if len(o.Locations) == 0 {
			o.Locations = []string{"East Terminal", "Port District", "Inland Depot"}
		}

		if len(o.Departments) == 0 {
			o.Departments = []string{"Fleet", "Dispatch", "Warehousing", "Finance"}
		}

		if o.Currency == "" {
			o.Currency = "SGD"
		}

		if o.Timezone == "" {
			o.Timezone = "Asia/Singapore"
		}

		o.StartHour = cmp.Or(o.StartHour, 6)
		o.EndHour = cmp.Or(o.EndHour, 20)
	}

	if len(o.Teams) == 0 {
		o.Teams = teams
	}

	o.Employees = cmp.Or(o.Employees, size)
	o.StartHour = cmp.Or(o.StartHour, 8)

	o.EndHour = cmp.Or(o.EndHour, 17)
	if o.Employees < 1 || o.Employees > 1000000 || o.StartHour < 0 || o.EndHour > 24 || o.StartHour >= o.EndHour || len(o.Holidays) > 366 {
		return fmt.Errorf("invalid workforce or business calendar")
	}

	e.holidays = map[string]bool{}

	for _, date := range o.Holidays {
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return fmt.Errorf("holiday: %w", err)
		}

		e.holidays[date] = true
	}

	return nil
}

func persistentEntity(entity string) bool {
	switch entity {
	case "employee", "organization", "department", "organizations_teams", "customer", "project", "repository", "service", "supplier", "contract", "marketplace_products":
		return true
	}

	return false
}

// Project the same memberships and business facts wherever an entity appears.
func (e *Engine) businessFields(s state, entity string, out map[string]any) {
	i := s.Page
	staff := uint64(max(1, e.org.Employees))
	employee := func(index uint64) string { return e.identityOf("employee", index%staff) }

	switch entity {
	case "employee":
		i %= staff
		out["access_groups"] = []string{"staff", e.employeeRole(i)}

		created := e.creation(s, entity, i)
		if e.employeeRole(i) == "member" && out["status"] == "employed" {
			transfer := created.AddDate(0, 6, int(i%30))
			if i%3 == 1 && transfer.Unix() <= s.At && len(e.org.Locations) > 1 {
				out["transferred_at"] = transfer.Format(time.RFC3339)
				out["previous_office"] = e.org.Locations[(e.teamOf(i)+1)%uint64(len(e.org.Locations))]
			}

			promotion := created.AddDate(1, 0, int(i%90))

			rate := e.org.Workforce.PromotionRate
			if promotion.Unix() <= s.At && (rate == nil || float64(fieldSeed(e.worldSeed, "employee", i, "promotion")%1000000) < *rate*1000000) {
				out["promoted_at"] = promotion.Format(time.RFC3339)
			}
		}
	case "organizations_teams":
		members := []string{}
		for j := e.teamStart(i); j < e.teamStart(i+1) && j < staff; j++ {
			members = append(members, employee(j))
		}

		out["members"] = members
	case "messaging_conversations", "messaging_messages", "messaging_attachments", "email_threads":
		conversation := e.entityIndex(entity, "messaging_conversations", i)

		members := []string{}
		for j := range e.participantCount(conversation) {
			members = append(members, employee(e.participant(conversation, j)))
		}

		out["participants"] = members
	case "build":
		out["committed_at"] = e.creation(s, entity, i).Add(-time.Duration(1+i%37) * time.Minute).Format(time.RFC3339)
	case "project":
		i = e.entityIndex(entity, entity, i)
		out["repositories"] = []string{e.identityOf("repository", i*2), e.identityOf("repository", i*2+1)}
	case "invoice":
		item := e.values(state{N: "invoicing", R: "items", Page: i, Day: s.Day, At: s.At})
		out["items"] = []any{map[string]any{"quantity": item["quantity"], "unit_price": item["unit_price"]}}
	}
}

func (e *Engine) identityOf(entity string, i uint64) string {
	return e.generators["uuid"](fieldSeed(e.worldSeed, entity, i, "uuid"))
}
