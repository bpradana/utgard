package orgsim

import (
	"slices"
	"time"
)

const (
	statusActive     = "active"
	statusBlocked    = "blocked"
	statusCancelled  = "cancelled"
	statusCompleted  = "completed"
	statusDeployed   = "deployed"
	statusDisabled   = "disabled"
	statusDraft      = "draft"
	statusEmployed   = "employed"
	statusFailed     = "failed"
	statusPassed     = "passed"
	statusReleased   = "released"
	statusRunning    = "running"
	statusStaged     = "staged"
	statusTerminated = "terminated"
	statusVoid       = "void"

	cancelledShare     = 11
	failedBuildShare   = 7
	failedRolloutShare = 9
	failedBackupShare  = 23

	orderDuration    = 48 * time.Hour
	deliveryDuration = 36 * time.Hour
	rolloutDuration  = 10 * time.Minute
	fileRetention    = 30 * 24 * time.Hour
	onboarding       = 7 * 24 * time.Hour
)

// progress sets the status that a record has reached, and how long it took.
type progress struct {
	source    *Source
	entity    string
	index     uint64
	initial   any // The first status in the scenario.
	values    row
	created   time.Time
	now       time.Time
	age       time.Duration
	variation uint64
	duration  time.Duration
}

func (s *Source) applyLifecycle(entity string, index uint64, now time.Time, values row) {
	created := values.time("created_at")
	choices := s.kinds[entity].fields["status"].choices

	if created.IsZero() || len(choices) == 0 || s.cancel(entity, index, created, values) {
		return
	}

	variation := s.hash(entity, index, "elapsed")
	event := progress{
		source: s, entity: entity, index: index, initial: choices[0], values: values, created: created, now: now,
		age: now.Sub(created), variation: variation, duration: minutes(variation, minutesPerHour, 480*minutesPerHour),
	}
	event.advance()

	status := values.status()
	if slices.Contains(s.kinds[entity].dated, status) && event.age > 0 {
		values[status+"_at"] = created.Add(min(event.duration, event.age)).Truncate(time.Second)
	}
}

// minutes returns a duration from low to low+spread-1 minutes.
func minutes(variation uint64, low, spread int) time.Duration {
	return time.Duration(low+upTo(variation, spread)) * time.Minute
}

// cancel applies one cancelled order to its whole chain.
func (s *Source) cancel(entity string, index uint64, created time.Time, values row) bool {
	root, _, _ := s.eventRoot(entity, index)
	if root != entityOrder || s.hash(entityOrder, index, statusCancelled)%cancelledShare != 0 {
		return false
	}

	switch entity {
	case entityInvoice, entityReceipt:
		values["status"] = statusVoid
	case entityInvoiceItem:
		values["status"] = "credited"
	case entityOrder, entityParcel, entityShipment, entityDelivery, "shipments_tracking":
		values["status"] = statusCancelled
		values["cancelled_at"] = created.Add(time.Minute)
	default:
		return false
	}

	return true
}

func (p *progress) set(status string, duration time.Duration) {
	p.values["status"], p.duration = status, duration
}

// advance leaves the random status of kinds that have no rule.
func (p *progress) advance() {
	switch p.entity {
	case entityReview, entityInbox, entityThread, entityDraft:
		p.personnel()
	case entityOrganization, entityTeam, entityProject, entityDepartment, entityEmployee:
		p.workforce()
	case entityMessage, entityReply, entityTicket, entityConversation, entityWorkspace:
		p.discussion()
	case entityEnvelope, "esignature_signers", entitySignature:
		p.signature()
	case entityAnalytics, entityExport, entityExportJob, entityExportFile:
		p.export()
	case entityInvoice, entityReceipt, entityOrder, entityParcel, entityShipment, entityDelivery, "shipments_tracking":
		p.commerce()
	default:
		p.software()
	}
}

func (p *progress) discussion() {
	if p.entity == entityMessage || p.entity == entityReply {
		p.duration = minutes(p.variation, 1, 15)

		return
	}

	p.duration = minutes(p.variation, 30, 120)
}

// personnel closes the records of someone who has left.
func (p *progress) personnel() {
	_, left := p.source.tenure(p.index)
	if left.IsZero() {
		return
	}

	p.duration = min(p.duration, left.Sub(p.created)-time.Second)
	if left.After(p.now) {
		return
	}

	switch p.entity {
	case entityReview:
		p.values["status"] = statusCompleted
	case entityInbox:
		p.values["status"] = statusDisabled
	case entityDraft:
		p.values["status"] = statusDraft
	}
}

func (p *progress) workforce() {
	switch {
	case p.entity == entityEmployee:
		p.employment()
	case p.entity != entityDepartment:
		p.values["status"] = statusActive
	case p.index < p.source.count(entityTeam):
		p.values["status"] = "staffed"
	default:
		p.values["status"] = "vacant"
	}
}

func (p *progress) employment() {
	_, left := p.source.tenure(p.index)

	switch {
	case p.source.employeeRole(p.index) != roleMember:
		p.values["status"] = statusEmployed
	case p.age < onboarding:
		p.values["status"] = "onboarding"
	case !left.IsZero() && !left.After(p.now):
		p.set(statusTerminated, left.Sub(p.created))
	case p.values["status"] != "on_leave":
		p.values["status"] = statusEmployed
	}
}

func (p *progress) commerce() {
	switch p.entity {
	case entityInvoice:
		p.reach("issued", "paid", minutes(p.variation, 25, 50))
	case entityReceipt:
		p.set("settled", time.Minute)
	case entityOrder:
		p.reach("pending", "fulfilled", orderDuration)
	case entityParcel:
		p.set("dispatched", minutes(p.variation, 3, 14))
	default:
		p.reach(p.initial, "delivered", deliveryDuration)
	}
}

// reach sets the last status when the record is old enough, and the first one until then.
func (p *progress) reach(first any, last string, duration time.Duration) {
	if p.age >= duration {
		p.set(last, duration)

		return
	}

	p.values["status"], p.duration = first, 0
}

// signature closes the signer with the signature, and the envelope a minute later.
func (p *progress) signature() {
	variation := p.source.hash(entitySignature, p.index, "elapsed")

	signed := p.source.creation(entitySignature, p.index).Add(minutes(variation, 5, 65))
	if p.entity == entityEnvelope {
		signed = signed.Add(time.Minute)
	}

	p.reach(p.initial, "signed", signed.Sub(p.created))
}

// export completes the job when its file is written.
func (p *progress) export() {
	switch p.entity {
	case entityAnalytics:
		if p.age >= time.Minute {
			p.values["status"] = "ready"
		}
	case entityExportFile:
		p.reach("available", "expired", fileRetention)
	default:
		p.reach(p.initial, statusCompleted, p.source.creation(entityExportFile, p.index).Sub(p.created))
	}
}

func (p *progress) software() {
	failed := p.source.hash(entityBuild, p.index, "outcome")%failedBuildShare == 0

	switch p.entity {
	case entityBuild, entityStage:
		p.pipeline(failed)
	case entityRollout:
		p.set(p.source.rolloutStatus(p.index), rolloutDuration)
	case "registry_packages":
		p.set(either(failed, "retired", "published"), time.Minute)
	case "registry_versions":
		p.set(either(failed, statusDraft, statusReleased), time.Minute)
	case "registry_releases":
		p.set(either(failed, statusStaged, statusReleased), time.Minute)
	case entityRevision:
		deployed := p.source.rolloutStatus(p.index) == statusDeployed
		p.set(either(deployed, statusReleased, statusStaged), time.Minute)
	case "backups_backups":
		result := either(p.variation%failedBackupShare == 0, statusFailed, statusCompleted)
		p.reach(statusRunning, result, minutes(p.variation, 5, 90))
	}
}

// pipeline closes the build a minute after its stage.
func (p *progress) pipeline(failed bool) {
	duration := minutes(p.source.hash(entityStage, p.index, "elapsed"), 3, 14)
	if p.entity == entityBuild {
		duration += p.source.creation(entityStage, p.index).Sub(p.created) + time.Minute
	}

	p.reach(statusRunning, either(failed, statusFailed, statusPassed), duration)
}

func (s *Source) rolloutStatus(index uint64) string {
	switch {
	case s.hash(entityBuild, index, "outcome")%failedBuildShare == 0:
		return statusBlocked
	case s.hash(entityRollout, index, "elapsed")%failedRolloutShare == 0:
		return statusFailed
	default:
		return statusDeployed
	}
}

func either(condition bool, yes, no string) string {
	if condition {
		return yes
	}

	return no
}
