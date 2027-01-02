package orgsim

import (
	"fmt"
	"maps"

	"github.com/bpradana/utgard"
)

const (
	entityAnalytics    = "analytics_datasets"
	entityArtifact     = "pipelines_artifacts"
	entityAttachment   = "messaging_attachments"
	entityBenefit      = "hr_benefits"
	entityBoard        = "collaboration_boards"
	entityBuild        = "build"
	entityContract     = "contract"
	entityConversation = "messaging_conversations"
	entityCustomer     = "customer"
	entityDelivery     = "fulfillment_deliveries"
	entityDepartment   = "department"
	entityDocument     = "document"
	entityDraft        = "email_drafts"
	entityEmployee     = "employee"
	entityEnvelope     = "esignature_envelopes"
	entityExport       = "exports_exports"
	entityExportFile   = "exports_files"
	entityExportJob    = "exports_jobs"
	entityInbox        = "email_inboxes"
	entityInvoice      = "invoice"
	entityInvoiceItem  = "invoicing_items"
	entityIssue        = "projects_issues"
	entityMessage      = "messaging_messages"
	entityMilestone    = "projects_milestones"
	entityOrder        = "order"
	entityOrganization = "organization"
	entityParcel       = "parcel"
	entityProduct      = "marketplace_products"
	entityProject      = "project"
	entityReceipt      = "invoicing_receipts"
	entityReply        = "support_replies"
	entityRepository   = "repository"
	entityReview       = "hr_reviews"
	entityRevision     = "deployments_revisions"
	entityRollout      = "deployments_rollouts"
	entityService      = "service"
	entityShipment     = "shipment"
	entitySignature    = "esignature_signatures"
	entityStage        = "pipelines_stages"
	entitySupportQueue = "support_queues"
	entityTask         = "collaboration_tasks"
	entityTeam         = "organizations_teams"
	entityThread       = "email_threads"
	entityTicket       = "support_tickets"
	entityWorkspace    = "collaboration_workspaces"
)

const (
	repositoriesPerProject  = 2
	buildsPerProject        = 8
	messagesPerConversation = 5
)

func ref(entity string, index uint64) utgard.Ref {
	return utgard.Ref{Kind: entity, Index: index}
}

// count returns the size of a collection. It also bounds references to an entity without records, such as commit.
func (s *Source) count(entity string) uint64 {
	count, ok := s.counts[entity]
	if !ok {
		return nonnegative(s.org.Business.Records)
	}

	return count
}

// prepareCounts makes a child collection as large as its parents need.
func (s *Source) prepareCounts() error {
	s.counts = s.org.counts(s.teamOf(nonnegative(s.org.Employees)-1) + 1)
	s.counts["commit"] = s.count(entityProject) * buildsPerProject

	fixed := maps.Clone(s.counts)

	for entity := range s.kinds {
		_, err := s.groupedCount(entity, fixed, map[string]bool{})
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *Source) groupedCount(entity string, fixed map[string]uint64, pending map[string]bool) (uint64, error) {
	if pending[entity] {
		return 0, fmt.Errorf("%q is in a cycle: %w", entity, errGroup)
	}

	_, known := fixed[entity]
	if known || len(s.kinds[entity].groups) == 0 {
		return s.count(entity), nil
	}

	pending[entity] = true
	defer delete(pending, entity)

	count := uint64(maxCount * maxGroupSize)

	for parent, size := range s.kinds[entity].groups {
		parents, err := s.groupedCount(parent, fixed, pending)
		if err != nil {
			return 0, err
		}

		count = min(count, parents*size)
	}

	s.counts[entity] = count

	return count, nil
}

// entityIndex returns the record of one entity that belongs to a record of another. It works in both directions, and
// the result always exists.
func (s *Source) entityIndex(from, to string, index uint64) uint64 {
	if from == to {
		return index
	}

	related, special := s.specialIndex(from, to, index)
	if !special {
		related = s.groupedIndex(from, to, index)
	}

	return related % s.count(to)
}

// specialIndex covers the relationships that depend on the roster or the project.
func (s *Source) specialIndex(from, to string, index uint64) (uint64, bool) {
	switch from {
	case entityOrganization:
		return 0, true
	case entityEmployee, entityReview, entityBenefit:
		return s.teamOf(index % s.count(entityEmployee)), to == entityTeam || to == entityDepartment
	case entityTeam:
		return s.teamStart(index), to == entityEmployee
	case entityDepartment:
		return s.teamStart(index % s.count(entityTeam)), to == entityEmployee
	case entityProject, entityMilestone, entityIssue, entityWorkspace, entityBoard, entityTask:
		return s.projectIndex(to, index)
	default:
		return 0, false
	}
}

func (s *Source) projectIndex(to string, index uint64) (uint64, bool) {
	switch to {
	case entityTeam:
		return s.teamOf(index % s.count(entityEmployee)), true
	case entityRepository:
		return index * repositoriesPerProject, true
	case entityBuild:
		return index * buildsPerProject, true
	default:
		return 0, false
	}
}

func (s *Source) groupedIndex(from, to string, index uint64) uint64 {
	size := s.kinds[from].groups[to]
	if size != 0 {
		return index / size
	}

	size = s.kinds[to].groups[from]
	if size != 0 {
		return index * size
	}

	return index
}
