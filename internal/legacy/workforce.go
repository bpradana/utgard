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
	TeamSize         SizeRange `json:"teamSize"                yaml:"teamSize"`
	ManagementLevels int       `json:"managementLevels"        yaml:"managementLevels"`
	TurnoverRate     *float64  `json:"turnoverRate,omitempty"  yaml:"turnoverRate"`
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
	workforce, comms := &o.Workforce, &o.Communications
	if workforce.TeamSize == (SizeRange{}) {
		workforce.TeamSize = SizeRange{6, 6}
	}

	if workforce.ManagementLevels == 0 {
		workforce.ManagementLevels = 2
	}

	if comms.ParticipantCount == (SizeRange{}) {
		comms.ParticipantCount = SizeRange{5, 5}
	}

	err := o.checkWorkforce()
	if err != nil {
		return err
	}

	err = o.checkCommunications()
	if err != nil {
		return err
	}

	return o.checkNames()
}

func (o *Organization) checkWorkforce() error {
	workforce := o.Workforce
	if workforce.TeamSize.Min < 1 ||
		workforce.TeamSize.Max < workforce.TeamSize.Min ||
		workforce.TeamSize.Max > 64 ||
		workforce.ManagementLevels < 1 ||
		workforce.ManagementLevels > 8 {
		return configError("invalid team size or management levels")
	}

	return o.checkRates()
}

func (o *Organization) checkRates() error {
	workforce := o.Workforce
	for _, p := range []*float64{workforce.TurnoverRate, workforce.PromotionRate} {
		if p != nil && (math.IsNaN(*p) || *p < 0 || *p > 1) {
			return configError("workforce rates must be between zero and one")
		}
	}

	return o.checkCounts()
}

func (o *Organization) checkCounts() error {
	for _, count := range []int{o.Business.Customers, o.Business.Suppliers, o.Business.ActiveProjects} {
		if count < 0 || count > 1000000 {
			return configError("invalid business count")
		}
	}

	return nil
}

func (o *Organization) checkCommunications() error {
	comms := &o.Communications
	if comms.ParticipantCount.Min < 2 ||
		comms.ParticipantCount.Max < comms.ParticipantCount.Min ||
		comms.ParticipantCount.Max > 32 {
		return configError("invalid participant count")
	}

	if comms.Vocabulary == "" {
		comms.Vocabulary = o.Profile
	}

	if topics(comms.Vocabulary) == nil {
		return configError(fmt.Sprintf("unknown communications vocabulary %q", comms.Vocabulary))
	}

	return nil
}

func (o *Organization) checkNames() error {
	for _, names := range [][]string{o.Teams, o.Departments, o.Locations, o.Communications.Topics} {
		seen := map[string]bool{}

		for _, name := range names {
			key := strings.ToLower(strings.TrimSpace(name))
			if key == "" || len(name) > 128 || seen[key] {
				return configError(fmt.Sprintf("invalid or duplicate profile entry %q", name))
			}

			seen[key] = true
		}
	}

	return nil
}

// Adjacent teams share a fixed total. Both lookup directions take constant
// time and space even when the workforce contains a million employees.
func (e *Engine) teamPair(pair uint64) (uint64, uint64) {
	r := e.org.Workforce.TeamSize

	total, first := nonnegative(r.Min+r.Max), nonnegative(r.Min)
	if r.Max > r.Min {
		first += fieldSeed(e.worldSeed, "team", pair, "size") % nonnegative(r.Max-r.Min+1)
	}

	return total, first
}

func (e *Engine) teamOf(index uint64) uint64 {
	r := e.org.Workforce.TeamSize
	total := nonnegative(r.Min + r.Max)
	pair := index / total

	_, first := e.teamPair(pair)
	if index%total >= first {
		return pair*teamsPerPair + 1
	}

	return pair * teamsPerPair
}

func (e *Engine) teamStart(t uint64) uint64 {
	total, first := e.teamPair(t / 2)

	return t/teamsPerPair*total + t%teamsPerPair*first
}

func (e *Engine) employeeRole(index uint64) string {
	if index == 0 {
		return "director"
	}

	if e.teamStart(e.teamOf(index)) == index {
		return "lead"
	}

	return roleMember
}

func (e *Engine) manager(index uint64) uint64 {
	team := e.teamOf(index)
	lead := e.teamStart(team)

	levels := nonnegative(e.org.Workforce.ManagementLevels)
	if levels == 1 {
		return 0
	}

	if index != lead {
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
	if to != entityEmployee {
		return e.entityIndex(from, to, s.Page)
	}

	switch from {
	case entityMessagingMessages, "messaging_attachments", entitySupportReplies:
	default:
		return e.entityIndex(from, to, s.Page)
	}

	index := s.Page % nonnegative(e.org.Employees)
	if from != entitySupportReplies {
		thread := s.Page / messagesPerThread
		index = e.participant(thread, s.Page%messagesPerThread%e.participantCount(thread))
	}

	return e.eligibleSender(s, from, index)
}

func (e *Engine) eligibleSender(s state, from string, index uint64) uint64 {
	lead := e.teamStart(e.teamOf(index))
	if lead == index {
		return index
	}

	hired := e.creation(s, entityEmployee, index)
	at := e.creation(s, from, s.Page)

	end := e.employeeTermination(index, hired)
	if at.Before(hired) || !end.IsZero() && !at.Add(15*time.Minute).Before(end) {
		if from != entitySupportReplies {
			return e.teamStart(e.teamOf((s.Page / messagesPerThread) % nonnegative(e.org.Employees)))
		}

		return lead
	}

	return index
}

func topics(profile string) []string {
	switch profile {
	case enterpriseProfile:
		return []string{
			"handover notes",
			"weekly report",
			"staffing plan",
			"budget draft",
			"review summary",
			"updated schedule",
		}

	case platformProfile:
		return []string{"rollout checklist", "incident review", "release notes", "migration plan"}

	case commerceProfile:
		return []string{"returns report", "stock update", "delivery estimate", "order backlog"}

	case "logistics":
		return []string{"dispatch schedule", "fleet review", "warehouse report", "route change"}

	case "financial-services":
		return []string{"settlement report", "risk review", "audit schedule", "payment reconciliation"}
	}

	return nil
}

func (e *Engine) message(seed string, index uint64) string {
	comms := e.org.Communications

	choices := comms.Topics
	if len(choices) == 0 {
		choices = topics(comms.Vocabulary)
	}

	topic := choices[fieldSeed(seed, "thread", index/5, "topic")%uint64(len(choices))]
	lines := [...]string{
		"Can we go over the %s after standup?",
		"I added my notes to the %s.",
		"I'll check the %s before lunch.",
		"Thanks for reviewing the %s.",
		"I've shared the latest %s with the team.",
	}

	return fmt.Sprintf(lines[index%5], topic)
}

func nonnegative(n int) uint64 {
	if n < 0 {
		return 0
	}

	return uint64(n)
}

const teamsPerPair = 2
