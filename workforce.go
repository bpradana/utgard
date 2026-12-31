package utgard

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// SizeRange specifies inclusive bounds for seeded group sizes.
type SizeRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// Workforce controls the reporting structure and career events.
type Workforce struct {
	TeamSize         SizeRange `json:"teamSize" yaml:"teamSize"`
	ManagementLevels int       `json:"managementLevels" yaml:"managementLevels"`
	TurnoverRate     *float64  `json:"turnoverRate,omitempty" yaml:"turnoverRate"`
	PromotionRate    *float64  `json:"promotionRate,omitempty" yaml:"promotionRate"`
}

// Business limits distinct identities. Zero keeps the original open-ended sequence.
type Business struct {
	Customers      int `json:"customers"`
	Suppliers      int `json:"suppliers"`
	ActiveProjects int `json:"activeProjects" yaml:"activeProjects"`
}

// Communications selects conversation sizes and shared topics.
type Communications struct {
	ParticipantCount SizeRange `json:"participantCount" yaml:"participantCount"`
	Vocabulary       string    `json:"vocabulary"`
	Topics           []string  `json:"topics,omitempty"`
}

func cloneRate(p *float64) *float64 {
	if p == nil {
		return nil
	}

	v := *p

	return &v
}

func (o *Organization) cloneSettings() {
	o.Workforce.TurnoverRate = cloneRate(o.Workforce.TurnoverRate)
	o.Workforce.PromotionRate = cloneRate(o.Workforce.PromotionRate)
	o.Communications.Topics = slices.Clone(o.Communications.Topics)
}

func (o *Organization) resolveSettings() error {
	w, c := &o.Workforce, &o.Communications
	if w.TeamSize == (SizeRange{}) {
		w.TeamSize = SizeRange{6, 6}
	}

	if w.ManagementLevels == 0 {
		w.ManagementLevels = 2
	}

	if c.ParticipantCount == (SizeRange{}) {
		c.ParticipantCount = SizeRange{5, 5}
	}

	if w.TeamSize.Min < 1 || w.TeamSize.Max < w.TeamSize.Min || w.TeamSize.Max > 64 || w.ManagementLevels < 1 || w.ManagementLevels > 8 {
		return fmt.Errorf("invalid team size or management levels")
	}

	for _, p := range []*float64{w.TurnoverRate, w.PromotionRate} {
		if p != nil && (math.IsNaN(*p) || *p < 0 || *p > 1) {
			return fmt.Errorf("workforce rates must be between zero and one")
		}
	}

	for _, count := range []int{o.Business.Customers, o.Business.Suppliers, o.Business.ActiveProjects} {
		if count < 0 || count > 1000000 {
			return fmt.Errorf("invalid business count")
		}
	}

	if c.ParticipantCount.Min < 2 || c.ParticipantCount.Max < c.ParticipantCount.Min || c.ParticipantCount.Max > 32 {
		return fmt.Errorf("invalid participant count")
	}

	if c.Vocabulary == "" {
		c.Vocabulary = o.Profile
	}

	if _, ok := topics[c.Vocabulary]; !ok {
		return fmt.Errorf("unknown communications vocabulary %q", c.Vocabulary)
	}

	for _, names := range [][]string{o.Teams, o.Departments, o.Locations, c.Topics} {
		seen := map[string]bool{}

		for _, name := range names {
			key := strings.ToLower(strings.TrimSpace(name))
			if key == "" || len(name) > 128 || seen[key] {
				return fmt.Errorf("invalid or duplicate profile entry %q", name)
			}

			seen[key] = true
		}
	}

	return nil
}

// Adjacent teams share a fixed total. Both lookup directions take constant
// time and space even when the workforce contains a million employees.
func (e *Engine) teamPair(pair uint64) (total, first uint64) {
	r := e.org.Workforce.TeamSize

	total, first = nonnegative(r.Min+r.Max), nonnegative(r.Min)
	if r.Max > r.Min {
		first += fieldSeed(e.worldSeed, "team", pair, "size") % nonnegative(r.Max-r.Min+1)
	}

	return
}

func (e *Engine) teamOf(i uint64) uint64 {
	r := e.org.Workforce.TeamSize
	total := nonnegative(r.Min + r.Max)
	pair := i / total

	_, first := e.teamPair(pair)
	if i%total >= first {
		return pair*2 + 1
	}

	return pair * 2
}

func (e *Engine) teamStart(t uint64) uint64 {
	total, first := e.teamPair(t / 2)
	return t/2*total + t%2*first
}

func (e *Engine) employeeRole(i uint64) string {
	if i == 0 {
		return "director"
	}

	if e.teamStart(e.teamOf(i)) == i {
		return "lead"
	}

	return "member"
}

func (e *Engine) manager(i uint64) uint64 {
	team := e.teamOf(i)
	lead := e.teamStart(team)

	levels := nonnegative(e.org.Workforce.ManagementLevels)
	if levels == 1 {
		return 0
	}

	if i != lead {
		return lead
	}
	// Leaders report up within a bounded chain of earlier teams.
	if team%(levels-1) == 0 {
		return 0
	}

	return e.teamStart(team - 1)
}

func (e *Engine) participantCount(thread uint64) uint64 {
	r := e.org.Communications.ParticipantCount

	n := nonnegative(r.Min)
	if r.Min != r.Max {
		n += fieldSeed(e.worldSeed, "thread", thread, "participants") % nonnegative(r.Max-r.Min+1)
	}

	return min(n, nonnegative(e.org.Employees))
}

// Include a permanent team lead so even the earliest threads have a sender.
func (e *Engine) participant(thread, slot uint64) uint64 {
	staff := nonnegative(e.org.Employees)
	owner := thread % staff

	lead := e.teamStart(e.teamOf(owner))
	if slot == 0 || lead == owner {
		return (owner + slot) % staff
	}

	if slot == 1 {
		return lead
	}

	if slot-1 < (lead+staff-owner)%staff {
		slot--
	}

	return (owner + slot) % staff
}

func (e *Engine) recordIndex(s state, from, to string) uint64 {
	if to != "employee" {
		return e.entityIndex(from, to, s.Page)
	}

	switch from {
	case "messaging_messages", "messaging_attachments", "support_replies":
	default:
		return e.entityIndex(from, to, s.Page)
	}

	i := s.Page % nonnegative(e.org.Employees)
	if from != "support_replies" {
		thread := s.Page / 5
		i = e.participant(thread, s.Page%5%e.participantCount(thread))
	}

	lead := e.teamStart(e.teamOf(i))
	if lead == i {
		return i
	}

	hired := e.creation(s, "employee", i)
	at := e.creation(s, from, s.Page)

	end := e.employeeTermination(i, hired)
	if at.Before(hired) || !end.IsZero() && !at.Add(15*time.Minute).Before(end) {
		if from != "support_replies" {
			return e.teamStart(e.teamOf((s.Page / 5) % nonnegative(e.org.Employees)))
		}

		return lead
	}

	return i
}

var topics = map[string][]string{
	"enterprise":         {"handover notes", "weekly report", "staffing plan", "budget draft", "review summary", "updated schedule"},
	"platform":           {"rollout checklist", "incident review", "release notes", "migration plan"},
	"commerce":           {"returns report", "stock update", "delivery estimate", "order backlog"},
	"logistics":          {"dispatch schedule", "fleet review", "warehouse report", "route change"},
	"financial-services": {"settlement report", "risk review", "audit schedule", "payment reconciliation"},
}

func (e *Engine) message(seed string, index uint64) string {
	c := e.org.Communications

	choices := c.Topics
	if len(choices) == 0 {
		choices = topics[c.Vocabulary]
	}

	topic := choices[fieldSeed(seed, "thread", index/5, "topic")%uint64(len(choices))]
	lines := [...]string{"Can we go over the %s after standup?", "I added my notes to the %s.", "I'll check the %s before lunch.", "Thanks for reviewing the %s.", "I've shared the latest %s with the team."}

	return fmt.Sprintf(lines[index%5], topic)
}

func nonnegative(n int) uint64 {
	if n < 0 {
		return 0
	}

	return uint64(n)
}
