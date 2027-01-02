package utgard

import (
	"slices"
	"strconv"
	"time"
)

// Each offset is measured in minutes from a shared business event.
type eventOffset struct {
	root    string
	minutes int
}

func eventOffsets() map[string]eventOffset {
	return map[string]eventOffset{
		entityEmailThreads:          {entityEmailInboxes, 1},
		entityEmailDrafts:           {entityEmailInboxes, 2},
		"documents_folders":         {entityDocument, 0},
		"documents_revisions":       {entityDocument, 10},
		entityEsignatureEnvelopes:   {entityDocument, 20},
		"esignature_signers":        {entityDocument, 25},
		"esignature_signatures":     {entityDocument, 40},
		entityInvoice:               {entityOrder, 10},
		"invoicing_items":           {entityOrder, 11},
		"parcel":                    {entityOrder, 30},
		"shipment":                  {entityOrder, 45},
		"shipments_tracking":        {entityOrder, 50},
		entityFulfillmentDeliveries: {entityOrder, 60},
		"invoicing_receipts":        {entityOrder, 90},
		"reconciliation_statements": {entityOrder, 100},
		"reconciliation_entries":    {entityOrder, 110},
		"reconciliation_matches":    {entityOrder, 120},
		"pipelines_stages":          {entityBuild, 1},
		"pipelines_artifacts":       {entityBuild, 25},
		"registry_packages":         {entityBuild, 27},
		"registry_versions":         {entityBuild, 29},
		"registry_releases":         {entityBuild, 32},
		"deployments_environments":  {entityBuild, 35},
		entityDeploymentsRollouts:   {entityBuild, 40},
		entityDeploymentsRevisions:  {entityBuild, 60},
		"analytics_dimensions":      {entityAnalyticsDatasets, 2},
		"analytics_reports":         {entityAnalyticsDatasets, 5},
		"reporting_reports":         {entityAnalyticsDatasets, 15},
		"reporting_schedules":       {entityAnalyticsDatasets, 20},
		"reporting_runs":            {entityAnalyticsDatasets, 25},
		entityExports:               {entityAnalyticsDatasets, 30},
		entityExportJobs:            {entityAnalyticsDatasets, 31},
		entityExportFiles:           {entityAnalyticsDatasets, 35},
		"collaboration_boards":      {entityCollaborationWorkspaces, 10},
		"collaboration_tasks":       {entityCollaborationWorkspaces, 15},
		entityProjectsIssues:        {entityProjectsMilestones, 10},
		entitySupportTickets:        {"support_queues", 10},
		entitySupportReplies:        {"support_queues", 20},
	}
}

func (e *Engine) workingDay(day time.Time) bool {
	return slices.Contains(e.org.Workdays, day.Weekday()) && !e.holidays[day.Format(time.DateOnly)]
}

// Walk local calendar dates, including across DST changes.
func (e *Engine) older(s state) (state, bool) {
	entity := e.catalog[s.N].Spec.Resources[s.R].Entity
	if entity == "" || persistentEntity(entity) {
		return s, false
	}

	day := time.Unix(s.At, 0).In(e.zone)

	s.Edge = "recent"
	if s.Day != 0 {
		day = time.Unix(s.Day, 0).In(e.zone)
		s.Edge = "previous_day"
	}

	day, earliest := e.historyBounds(s, entity, day)
	for !day.Before(earliest) {
		end := time.Date(day.Year(), day.Month(), day.Day(), e.org.EndHour, 0, 0, 0, e.zone)
		if e.workingDay(day) && day.Unix() != 0 && end.Add(3*time.Hour).Unix() <= s.At {
			s.Day = day.Unix()
			e.selectThread(&s, entity)

			return s, true
		}

		day = day.AddDate(0, 0, -1)
	}

	return s, false
}

const (
	entityEmailInboxes = "email_inboxes"
	entityEmailThreads = "email_threads"
	entityEmailDrafts  = "email_drafts"
	entityHRReviews    = "hr_reviews"
	entityHRBenefits   = "hr_benefits"
)

func personnelEvent(entity string) bool {
	switch entity {
	case entityHRReviews, entityHRBenefits, entityEmailInboxes, entityEmailThreads, entityEmailDrafts:
		return true
	}

	return false
}

func (e *Engine) tenure(s state, index uint64) (time.Time, time.Time) {
	employee := index % nonnegative(e.org.Employees)
	hired := e.creation(s, entityEmployee, employee)

	return hired, e.employeeTermination(employee, hired)
}

func (e *Engine) midnight(at time.Time) time.Time {
	day := at.In(e.zone)

	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, e.zone)
}

func (e *Engine) historyBounds(s state, entity string, day time.Time) (time.Time, time.Time) {
	earliest := e.established
	if personnelEvent(entity) {
		hired, end := e.tenure(s, s.Page)
		earliest = e.midnight(hired)

		if !end.IsZero() && day.After(end) {
			day = end
		}
	}

	return e.midnight(day).AddDate(0, 0, -1), earliest
}

// A dated view reached from another resource may fall outside the employee's tenure.
func (e *Engine) personnelTime(s state, index uint64, at time.Time) time.Time {
	hired, end := e.tenure(s, index)
	if !end.IsZero() && !at.Before(e.midnight(end)) {
		last := e.midnight(end).AddDate(0, 0, -1)
		for !e.workingDay(last) {
			last = last.AddDate(0, 0, -1)
		}

		local := at.In(e.zone)
		at = time.Date(last.Year(), last.Month(), last.Day(), local.Hour(), local.Minute(), local.Second(), 0, e.zone)
	}

	if at.Before(hired) {
		return hired
	}

	return at
}

// Related events use a common business date with ordered offsets.
func (e *Engine) creation(s state, entity string, index uint64) time.Time {
	if e.existsAtOpening(entity, index) {
		return e.opening
	}

	group, index, offset := e.eventRoot(entity, index)

	if persistentEntity(entity) {
		s.Day = 0
	}

	variation := fieldSeed(e.daySeed(s), group, index, "created_at")
	offset += offset * time.Duration(variation%25) / percentScale
	at := e.businessTime(s, eventDays(entity, group, variation), variation)

	switch group {
	case entityHRReviews, entityHRBenefits, entityEmailInboxes:
		at = e.personnelTime(s, index, at)
		offset = min(offset, e.midnight(at).AddDate(0, 0, 1).Sub(at)-time.Second)
	case entityBuild, entityProjectsMilestones, entityCollaborationWorkspaces:
		// A project is persistent across dated views. Keep its children on a
		// common clock, including when a short company history compresses dates.
		start := e.creation(s, entityProject, e.entityIndex(group, entityProject, index))
		if group == entityBuild {
			start = start.Add(time.Duration(2+index%37) * time.Minute)
		}

		if at.Before(start) {
			at = start
		}
	}

	return at.Add(offset).UTC()
}

func (e *Engine) daySeed(s state) string {
	if s.Day == 0 {
		return e.worldSeed
	}

	return e.worldSeed + "/" + strconv.FormatInt(s.Day, 10)
}

// Tenure is fixed by the roster, independent of the observation clock.
func (e *Engine) employeeTermination(index uint64, created time.Time) time.Time {
	if e.employeeRole(index) != roleMember {
		return time.Time{}
	}

	variation := fieldSeed(e.worldSeed, entityEmployee, index, "status")

	leaves := variation%turnoverBuckets == leavingBucket
	if rate := e.org.Workforce.TurnoverRate; rate != nil {
		leaves = float64(variation>>11)/(1<<floatPrecision) < *rate
	}

	if !leaves {
		return time.Time{}
	}

	end := created.In(e.zone).AddDate(0, 0, 30+int(fieldSeed(e.worldSeed, entityEmployee, index, "tenure")%730))
	for !e.workingDay(end) {
		end = end.AddDate(0, 0, 1)
	}

	return end.UTC()
}

func (e *Engine) lifecycle(s state, resource Resource, fields map[string]string) {
	created, err := time.Parse(time.RFC3339, fields["created_at"])
	if err != nil || len(resource.Fields["status"].Values) == 0 {
		return
	}

	age := time.Unix(s.At, 0).Sub(created)

	seed := e.daySeed(s)
	if fieldSeed(seed, entityOrder, s.Page, "cancelled")%11 == 0 && applyCancellation(resource.Entity, fields, created) {
		return
	}

	event := progress{
		engine:    e,
		view:      s,
		spec:      resource,
		fields:    fields,
		created:   created,
		age:       age,
		seed:      seed,
		variation: fieldSeed(seed, resource.Entity, s.Page, "elapsed"),
		failed:    fieldSeed(seed, entityBuild, s.Page, "outcome")%7 == 0,
		duration:  0,
	}
	event.advance()
	elapsed := event.duration

	if status := fields["status"]; slices.Contains(resource.Dated, status) && age > 0 {
		fields[status+"_at"] = created.Add(min(elapsed, age)).Format(time.RFC3339)
	}
}

func (e *Engine) selectThread(s *state, entity string) {
	if entity == entityMessagingConversations && e.org.Employees > messagesPerThread {
		s.Page += 1 + fieldSeed(e.daySeed(*s), entity, 0, "thread")%nonnegative((e.org.Employees-1)/messagesPerThread)
	}
}

func (e *Engine) eventRoot(entity string, index uint64) (string, uint64, time.Duration) {
	group := entity
	offset := time.Duration(0)

	if event, ok := e.events[entity]; ok {
		group = event.root
		offset = time.Duration(event.minutes) * time.Minute
	}

	switch entity {
	case entityMessagingMessages, "messaging_attachments":
		group = entityMessagingConversations
		offset = time.Duration(index%5+1) * time.Minute
		index /= 5
	}

	return group, index, offset
}

func eventDays(entity, group string, variation uint64) int {
	days := int(variation % 730)
	if entity == entityEmployee || entity == entityProject {
		days = int(variation % 45)
	}

	if group == entityDocument || group == entityOrder || group == entityBuild {
		days += 60
		if group == entityOrder && variation%4 == 0 {
			// Seasonal sales concentrate part of the volume near the year end.
			days = seasonStart + int(variation>>16%60) + yearLength*int(variation>>22%2)
		}
	}

	return days
}

func (e *Engine) businessTime(s state, days int, variation uint64) time.Time {
	day := e.established.AddDate(0, 0, days)
	if s.Day != 0 {
		day = time.Unix(s.Day, 0).UTC()
	}

	day = day.In(e.zone)
	hour := e.org.StartHour + int((variation>>hourShift)%65536)%(e.org.EndHour-e.org.StartHour)
	at := time.Date(day.Year(), day.Month(), day.Day(), hour, int(variation>>20%60), int(variation>>32%60), 0, e.zone)

	// Anchor historical records to the date the world was initialized.
	cutoff := min(s.At, e.reference.Unix())
	if s.Day != 0 {
		cutoff = s.At
	}

	latest := time.Unix(cutoff, 0).Add(-3 * time.Hour)
	if at.After(latest) {
		at = at.AddDate(0, 0, -int(at.Sub(latest).Hours()/24)-1)
	}

	for !e.workingDay(at) {
		at = at.AddDate(0, 0, -1)
	}

	for at.Before(e.established) || !e.workingDay(at) {
		at = at.AddDate(0, 0, 1)
	}

	return at
}

func applyCancellation(entity string, fields map[string]string, created time.Time) bool {
	switch entity {
	case entityOrder, "parcel", "shipment", entityFulfillmentDeliveries, "shipments_tracking":
		fields["status"] = "cancelled"
		fields["cancelled_at"] = created.Add(time.Minute).Format(time.RFC3339)

		return true
	case entityInvoice, "invoicing_receipts":
		fields["status"] = statusVoid

		return true
	case "invoicing_items":
		fields["status"] = "credited"

		return true
	}

	return false
}

type progress struct {
	engine    *Engine
	view      state
	spec      Resource
	fields    map[string]string
	created   time.Time
	age       time.Duration
	seed      string
	variation uint64
	failed    bool
	duration  time.Duration
}

func (event *progress) initialDuration() {
	event.duration = time.Duration(1+event.variation%480) * time.Hour
	if event.view.Day != 0 {
		event.duration = time.Duration(1+event.variation%90) * time.Minute
	}
}

func (event *progress) advance() {
	event.initialDuration()

	switch event.spec.Entity {
	case entityHRReviews, entityEmailInboxes, entityEmailThreads, entityEmailDrafts:
		event.personnel()
	case entityOrganization, entityOrganizationsTeams, entityProject, entityDepartment, entityEmployee:
		event.workforce()
	case entitySupportTickets, entityMessagingConversations, entityCollaborationWorkspaces:
		event.duration = time.Duration(30+event.variation%120) * time.Minute
	case entityMessagingMessages, entitySupportReplies:
		event.duration = time.Duration(1+event.variation%15) * time.Minute
	case entityEsignatureEnvelopes, "esignature_signers", "esignature_signatures":
		event.signature()
	case entityAnalyticsDatasets, entityExports, entityExportJobs, entityExportFiles,
		entityBuild, "pipelines_stages", "registry_packages", "registry_versions", "registry_releases",
		entityDeploymentsRevisions, entityDeploymentsRollouts, "backups_backups":
		event.delivery()
	default:
		event.commerce()
	}
}

func (event *progress) personnel() {
	_, end := event.engine.tenure(event.view, event.view.Page)
	if end.IsZero() {
		return
	}

	event.duration = min(event.duration, end.Sub(event.created)-time.Second)
	if end.Unix() > event.view.At {
		return
	}

	switch event.spec.Entity {
	case entityHRReviews:
		event.fields["status"] = statusCompleted
	case entityEmailInboxes:
		event.fields["status"] = "disabled"
	case entityEmailDrafts:
		event.fields["status"] = "draft"
	}
}

func (event *progress) delivery() {
	switch event.spec.Entity {
	case entityAnalyticsDatasets, entityExports, entityExportJobs, entityExportFiles:
		event.exportProgress()
	case entityBuild, "pipelines_stages":
		event.pipeline()
	case entityDeploymentsRollouts:
		event.rollout()
	case "backups_backups":
		event.backup()
	default:
		event.release()
	}
}

func (event *progress) workforce() {
	switch event.spec.Entity {
	case entityOrganization, entityOrganizationsTeams, entityProject:
		event.fields["status"] = statusActive
	case entityDepartment:
		event.fields["status"] = "staffed"
		if event.view.Page >= event.engine.teamCount() {
			event.fields["status"] = "vacant"
		}
	case entityEmployee:
		event.employment()
	}
}

func (event *progress) commerce() {
	switch event.spec.Entity {
	case entityInvoice:
		event.fields["status"] = "issued"

		event.duration = time.Duration(25+event.variation%50) * time.Minute
		if event.age >= event.duration {
			event.fields["status"] = "paid"
		}
	case "invoicing_receipts":
		event.fields["status"] = "settled"
		event.duration = time.Minute
	case entityOrder:
		event.fields["status"] = "pending"

		event.duration = orderDuration
		if event.age >= event.duration {
			event.fields["status"] = "fulfilled"
		}
	case "parcel":
		event.fields["status"] = "dispatched"
		event.duration = time.Duration(3+event.variation%14) * time.Minute
	case "shipment", entityFulfillmentDeliveries, "shipments_tracking":
		event.shipment()
	}
}

func (event *progress) shipment() {
	event.fields["status"] = "delivered"

	event.duration = deliveryDuration
	if event.age < event.duration {
		event.fields["status"] = event.spec.Fields["status"].Values[0]
		event.duration = time.Minute
	}
}

func (event *progress) signature() {
	event.fields["status"] = "signed"

	// The signer and the signature describe the same event. The
	// envelope is closed only once that signature has been recorded.
	variation := fieldSeed(event.seed, "esignature_signatures", event.view.Page, "elapsed")
	signed := event.engine.creation(event.view, "esignature_signatures", event.view.Page)

	signed = signed.Add(time.Duration(5+variation%65) * time.Minute)
	if event.spec.Entity == entityEsignatureEnvelopes {
		signed = signed.Add(time.Minute)
	}

	event.duration = signed.Sub(event.created)
	if event.age < event.duration {
		event.fields["status"] = event.spec.Fields["status"].Values[0]
		event.duration = 0
	}
}

func (event *progress) pipeline() {
	event.fields["status"] = "passed"
	if event.failed {
		event.fields["status"] = statusFailed
	}

	variation := fieldSeed(event.seed, "pipelines_stages", event.view.Page, "elapsed")

	event.duration = time.Duration(3+variation%14) * time.Minute
	if event.spec.Entity == entityBuild {
		stage := event.engine.creation(event.view, "pipelines_stages", event.view.Page)
		event.duration += stage.Sub(event.created) + time.Minute
	}

	if event.age < event.duration {
		event.fields["status"] = "running"
	}
}

func (event *progress) release() {
	event.duration = time.Minute

	switch event.spec.Entity {
	case "registry_packages":
		event.fields["status"] = "published"
		if event.failed {
			event.fields["status"] = "retired"
		}
	case "registry_versions":
		event.fields["status"] = "released"
		if event.failed {
			event.fields["status"] = "draft"
		}
	default:
		event.fields["status"] = "released"
		if event.failed || event.rolloutFailed() {
			event.fields["status"] = "staged"
		}
	}
}

func (event *progress) rollout() {
	event.fields["status"] = "deployed"
	event.duration = rolloutDuration

	if event.failed {
		event.fields["status"] = "blocked"
	} else if event.variation%9 == 0 {
		event.fields["status"] = statusFailed
	}
}

func (event *progress) employment() {
	end := event.engine.employeeTermination(event.view.Page, event.created)
	switch {
	case event.engine.employeeRole(event.view.Page) != roleMember:
		event.fields["status"] = statusEmployed
	case event.age < 7*24*time.Hour:
		event.fields["status"] = "onboarding"
	case !end.IsZero() && end.Unix() <= event.view.At:
		event.fields["status"] = "terminated"
		event.duration = end.Sub(event.created)
	case event.fields["status"] != "on_leave":
		event.fields["status"] = statusEmployed
	}
}

func (event *progress) backup() {
	event.fields["status"] = "running"

	event.duration = time.Duration(5+event.variation%90) * time.Minute
	if event.age >= event.duration {
		event.fields["status"] = statusCompleted
		if event.variation%23 == 0 {
			event.fields["status"] = statusFailed
		}
	}
}

const messagesPerThread = 5

func (e *Engine) existsAtOpening(entity string, index uint64) bool {
	return entity == entityOrganization ||
		entity == entityDepartment ||
		entity == entityOrganizationsTeams ||
		entity == entityEmployee &&
			e.employeeRole(index) != roleMember
}

func (event *progress) rolloutFailed() bool {
	return event.spec.Entity == entityDeploymentsRevisions &&
		fieldSeed(event.seed, entityDeploymentsRollouts, event.view.Page, "elapsed")%9 == 0
}

const (
	percentScale     = 100
	turnoverBuckets  = 4
	leavingBucket    = 3
	floatPrecision   = 53
	seasonStart      = 300
	yearLength       = 365
	hourShift        = 12
	orderDuration    = 48 * time.Hour
	deliveryDuration = 36 * time.Hour
	rolloutDuration  = 10 * time.Minute
)

// The job finishes when its file is written. The parent records the same completion time.
func (event *progress) exportProgress() {
	switch event.spec.Entity {
	case entityAnalyticsDatasets:
		if event.age >= time.Minute {
			event.fields["status"] = "ready"
		}
	case entityExportFiles:
		const retention = 30 * 24 * time.Hour

		event.duration = retention

		event.fields["status"] = "available"
		if event.age >= retention {
			event.fields["status"] = "expired"
		}
	default:
		file := event.engine.creation(event.view, entityExportFiles, event.view.Page)

		event.duration = file.Sub(event.created)
		if event.age >= event.duration {
			event.fields["status"] = statusCompleted
		}
	}
}
