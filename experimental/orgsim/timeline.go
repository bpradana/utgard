package orgsim

import "time"

const (
	maxCommitMinutes = 37
	hiringDays       = 45 // Staff and projects come first, because other records refer to them.
	leadDays         = 60
	seasonStart      = 300
	seasonDays       = 60
	yearDays         = 365
	shortestTenure   = 30
	tenureDays       = 730
	busyShare        = 4 // A quarter of the orders falls in the busy season.
	leavingShare     = 4
	percent          = 100
	offsetSpread     = 25
	minutesPerHour   = 60
	floatBits        = 53 // The bits of a hash that a float64 can hold.
	spareBits        = 64 - floatBits

	// Different bits of one hash choose the parts of a date.
	hourShift, minuteShift, dayShift, yearShift, secondShift = 12, 20, 16, 22, 32
)

// eventOffset places a record a number of minutes after the root of its chain.
type eventOffset struct {
	root    string
	minutes int
}

func eventOffsets() map[string]eventOffset {
	return map[string]eventOffset{
		entityThread:                {entityInbox, 1},
		entityDraft:                 {entityInbox, 2},
		"documents_folders":         {entityDocument, 0},
		"documents_revisions":       {entityDocument, 10},
		entityEnvelope:              {entityDocument, 20},
		"esignature_signers":        {entityDocument, 25},
		entitySignature:             {entityDocument, 40},
		entityInvoice:               {entityOrder, 10},
		entityInvoiceItem:           {entityOrder, 11},
		entityParcel:                {entityOrder, 30},
		entityShipment:              {entityOrder, 45},
		"shipments_tracking":        {entityOrder, 50},
		entityDelivery:              {entityOrder, 60},
		entityReceipt:               {entityOrder, 90},
		"reconciliation_statements": {entityOrder, 100},
		"reconciliation_entries":    {entityOrder, 110},
		"reconciliation_matches":    {entityOrder, 120},
		entityStage:                 {entityBuild, 1},
		entityArtifact:              {entityBuild, 25},
		"registry_packages":         {entityBuild, 27},
		"registry_versions":         {entityBuild, 29},
		"registry_releases":         {entityBuild, 32},
		"deployments_environments":  {entityBuild, 35},
		entityRollout:               {entityBuild, 40},
		entityRevision:              {entityBuild, 60},
		"analytics_dimensions":      {entityAnalytics, 2},
		"analytics_reports":         {entityAnalytics, 5},
		"reporting_reports":         {entityAnalytics, 15},
		"reporting_schedules":       {entityAnalytics, 20},
		"reporting_runs":            {entityAnalytics, 25},
		entityExport:                {entityAnalytics, 30},
		entityExportJob:             {entityAnalytics, 31},
		entityExportFile:            {entityAnalytics, 35},
		entityBoard:                 {entityWorkspace, 10},
		entityTask:                  {entityWorkspace, 15},
		entityIssue:                 {entityMilestone, 10},
		entityTicket:                {entitySupportQueue, 10},
		entityReply:                 {entitySupportQueue, 20},
	}
}

// creation returns when a record was created. It depends on the reference time, but not on the clock.
func (s *Source) creation(entity string, index uint64) time.Time {
	if s.existsAtOpening(entity, index) {
		return s.opening
	}

	root, index, offset := s.eventRoot(entity, index)
	variation := s.hash(root, index, "created_at")
	offset += offset * time.Duration(variation%offsetSpread) / percent
	created := s.businessTime(s.eventDay(entity, root, variation), variation)

	switch root {
	case entityReview, entityBenefit, entityInbox:
		created = s.duringTenure(index, created)
		offset = min(offset, s.midnight(created).AddDate(0, 0, 1).Sub(created)-time.Second)
	case entityBuild, entityMilestone, entityWorkspace:
		// A short company history can move a record before its project.
		start := s.creation(entityProject, s.entityIndex(root, entityProject, index))
		if root == entityBuild {
			start = start.Add(time.Duration(2+index%maxCommitMinutes) * time.Minute)
		}

		if created.Before(start) {
			created = start
		}
	}

	return created.Add(offset).Truncate(time.Second).UTC()
}

func (s *Source) existsAtOpening(entity string, index uint64) bool {
	switch entity {
	case entityOrganization, entityDepartment, entityTeam:
		return true
	default:
		return entity == entityEmployee && s.employeeRole(index) != roleMember
	}
}

func (s *Source) eventRoot(entity string, index uint64) (string, uint64, time.Duration) {
	if entity == entityMessage || entity == entityAttachment {
		offset := time.Duration(index%messagesPerConversation+1) * time.Minute

		return entityConversation, index / messagesPerConversation, offset
	}

	event, ok := s.events[entity]
	if !ok {
		return entity, index, 0
	}

	return event.root, index, time.Duration(event.minutes) * time.Minute
}

// eventDay returns the number of days after the establishment.
func (s *Source) eventDay(entity, root string, variation uint64) int {
	span := max(1, int(s.reference.Sub(s.established).Hours()/hoursPerDay))

	if entity == entityEmployee || entity == entityProject {
		return upTo(variation, min(hiringDays, span))
	}

	switch root {
	case entityOrder:
		if variation%busyShare == 0 && span > yearDays {
			return busyDay(variation, span/yearDays)
		}
	case entityDocument, entityBuild:
	default:
		return upTo(variation, span)
	}

	return min(leadDays, span-1) + upTo(variation, max(1, span-leadDays))
}

// busyDay returns a day near the end of one of the years.
func busyDay(variation uint64, years int) int {
	return seasonStart + upTo(variation>>dayShift, seasonDays) + yearDays*upTo(variation>>yearShift, years)
}

// upTo returns a number from 0 to limit-1.
func upTo(number uint64, limit int) int {
	return int(number % nonnegative(limit)) //nolint:gosec // The result is smaller than limit.
}

// businessTime returns a time within office hours on a working day, early enough to complete its chain.
func (s *Source) businessTime(days int, variation uint64) time.Time {
	day := s.established.AddDate(0, 0, days)
	hour := s.org.StartHour + upTo(variation>>hourShift, s.org.EndHour-s.org.StartHour)
	minute, second := upTo(variation>>minuteShift, minutesPerHour), upTo(variation>>secondShift, minutesPerHour)
	created := time.Date(day.Year(), day.Month(), day.Day(), hour, minute, second, 0, s.zone)
	latest := s.reference.Add(-settlingTime)

	for created.After(latest) || !s.workingDay(created) && created.After(s.opening) {
		created = created.AddDate(0, 0, -1)
	}

	for created.Before(s.established) || !s.workingDay(created) {
		created = created.AddDate(0, 0, 1)
	}

	return created
}

func (s *Source) midnight(at time.Time) time.Time {
	return s.hourOf(at.In(s.zone), 0)
}

// tenure returns the first and last moment of a job. The last one is zero for a person who does not leave.
func (s *Source) tenure(index uint64) (time.Time, time.Time) {
	employee := index % s.count(entityEmployee)
	hired := s.creation(entityEmployee, employee)

	if !s.leaves(employee) {
		return hired, time.Time{}
	}

	days := shortestTenure + upTo(s.hash(entityEmployee, employee, "tenure"), tenureDays)

	left := hired.In(s.zone).AddDate(0, 0, days)
	for !s.workingDay(left) {
		left = left.AddDate(0, 0, 1)
	}

	return hired, left.UTC()
}

func (s *Source) leaves(employee uint64) bool {
	if s.employeeRole(employee) != roleMember {
		return false
	}

	variation := s.hash(entityEmployee, employee, "leaves")

	rate := s.org.Workforce.TurnoverRate
	if rate == nil {
		return variation%leavingShare == 0
	}

	return float64(variation>>spareBits)/(1<<floatBits) < *rate
}

// duringTenure moves a personnel record into the time of the job.
func (s *Source) duringTenure(index uint64, created time.Time) time.Time {
	hired, left := s.tenure(index)

	if !left.IsZero() && !created.Before(s.midnight(left)) {
		last := s.midnight(left).AddDate(0, 0, -1)
		for !s.workingDay(last) {
			last = last.AddDate(0, 0, -1)
		}

		clock := created.In(s.zone)
		created = time.Date(last.Year(), last.Month(), last.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, s.zone)
	}

	if created.Before(hired) {
		return hired
	}

	return created
}
