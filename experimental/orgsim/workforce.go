package orgsim

import "time"

const (
	roleDirector = "director"
	roleLead     = "lead"
	roleMember   = "member"

	teamsPerPair = 2
	rateScale    = 1_000_000
	lastReply    = 15 * time.Minute
)

// teamPair returns the size of two adjacent teams and of the first one. Every pair has the same total, so both
// directions of the lookup take constant time, even with a million employees.
func (s *Source) teamPair(pair uint64) (uint64, uint64) {
	size := s.org.Workforce.TeamSize
	first := nonnegative(size.Min) + s.hash("team", pair, "size")%nonnegative(size.Max-size.Min+1)

	return nonnegative(size.Min + size.Max), first
}

func (s *Source) teamOf(employee uint64) uint64 {
	total := nonnegative(s.org.Workforce.TeamSize.Min + s.org.Workforce.TeamSize.Max)
	pair := employee / total

	_, first := s.teamPair(pair)
	if employee%total >= first {
		return pair*teamsPerPair + 1
	}

	return pair * teamsPerPair
}

// teamStart returns the lead, who is the first employee of a team.
func (s *Source) teamStart(team uint64) uint64 {
	total, first := s.teamPair(team / teamsPerPair)

	return team/teamsPerPair*total + team%teamsPerPair*first
}

func (s *Source) employeeRole(employee uint64) string {
	switch employee {
	case 0:
		return roleDirector
	case s.teamStart(s.teamOf(employee)):
		return roleLead
	default:
		return roleMember
	}
}

func (s *Source) manager(employee uint64) uint64 {
	team := s.teamOf(employee)
	lead := s.teamStart(team)
	levels := nonnegative(s.org.Workforce.ManagementLevels)

	switch {
	case levels == 1:
		return 0
	case employee != lead:
		return lead
	case team%(levels-1) == 0:
		return 0
	default:
		// Leads report to the previous team, so a chain never exceeds the number of levels.
		return s.teamStart(team - 1)
	}
}

func (s *Source) managerRef(employee uint64) any {
	if employee == 0 {
		return nil
	}

	return ref(entityEmployee, s.manager(employee))
}

func (s *Source) jobTitle(employee uint64) string {
	department := s.org.Departments[s.entityIndex(entityEmployee, entityDepartment, employee)]

	switch s.employeeRole(employee) {
	case roleDirector:
		return "Director of " + department
	case roleLead:
		return department + " Lead"
	default:
		titles := []string{"Analyst", "Specialist", "Coordinator", "Associate"}

		return department + " " + pick(titles, employee)
	}
}

func (s *Source) promoted(employee uint64) bool {
	rate := s.org.Workforce.PromotionRate

	return rate == nil || float64(s.hash(entityEmployee, employee, "promotion")%rateScale) < *rate*rateScale
}

func (s *Source) teamMembers(team uint64) []any {
	var members []any

	for employee := s.teamStart(team); employee < min(s.teamStart(team+1), s.count(entityEmployee)); employee++ {
		members = append(members, ref(entityEmployee, employee))
	}

	return members
}

func (s *Source) participantCount(conversation uint64) uint64 {
	size := s.org.Communications.ParticipantCount
	count := nonnegative(size.Min) + s.hash("thread", conversation, "participants")%nonnegative(size.Max-size.Min+1)

	return min(count, s.count(entityEmployee))
}

// participant returns one member of a conversation. Slot 1 is a team lead who never leaves, so even the oldest
// conversation has someone to write in it.
func (s *Source) participant(conversation, slot uint64) uint64 {
	staff := s.count(entityEmployee)
	owner := conversation % staff
	lead := s.teamStart(s.teamOf(owner))

	switch {
	case slot == 0 || lead == owner:
		return (owner + slot) % staff
	case slot == 1:
		return lead
	case slot-1 < (lead+staff-owner)%staff:
		return (owner + slot - 1) % staff
	default:
		return (owner + slot) % staff
	}
}

func (s *Source) participants(conversation uint64) []any {
	members := make([]any, s.participantCount(conversation))
	for slot := range members {
		members[slot] = ref(entityEmployee, s.participant(conversation, nonnegative(slot)))
	}

	return members
}

// recordIndex is entityIndex, except that the author of a message takes part in its conversation.
func (s *Source) recordIndex(from, to string, index uint64) uint64 {
	if to != entityEmployee {
		return s.entityIndex(from, to, index)
	}

	switch from {
	case entityMessage, entityAttachment:
		conversation := index / messagesPerConversation
		slot := index % messagesPerConversation % s.participantCount(conversation)
		owner := conversation % s.count(entityEmployee)

		return s.availableAuthor(from, index, s.participant(conversation, slot), s.teamStart(s.teamOf(owner)))
	case entityReply:
		author := index % s.count(entityEmployee)

		return s.availableAuthor(from, index, author, s.teamStart(s.teamOf(author)))
	default:
		return s.entityIndex(from, to, index)
	}
}

// availableAuthor replaces an author who was not employed at the time of the record.
func (s *Source) availableAuthor(from string, index, author, lead uint64) uint64 {
	hired, left := s.tenure(author)
	written := s.creation(from, index)

	if written.Before(hired) || !left.IsZero() && !written.Add(lastReply).Before(left) {
		return lead
	}

	return author
}
