package orgsim

import (
	"fmt"
	"strings"
)

func (s *Source) businessText(entity string, index uint64) string {
	switch entity {
	case entityMessage:
		return s.message(index)
	case entityReply:
		return "We are checking your request (" + s.businessText(entityTicket, index) + ")."
	}

	number := s.hash(entity, index, generatorText)

	parts, known := phrases()[entity]
	if !known {
		parts = defaultPhrases()
	}

	var text strings.Builder

	for _, options := range parts {
		text.WriteString(pick(options, number))
		number /= uint64(len(options))
	}

	return text.String()
}

// message keeps one topic through a conversation.
func (s *Source) message(index uint64) string {
	choices := s.org.Communications.Topics
	if len(choices) == 0 {
		choices = topics(s.org.Communications.Vocabulary)
	}

	topic := pick(choices, s.hash("thread", index/messagesPerConversation, "topic"))

	return fmt.Sprintf([messagesPerConversation]string{
		"Can we go over the %s after standup?",
		"I added my notes to the %s.",
		"I'll check the %s before lunch.",
		"Thanks for reviewing the %s.",
		"I've shared the latest %s with the team.",
	}[index%messagesPerConversation], topic)
}

func sentence(number uint64) string {
	subjects := topics(enterpriseProfile)

	return fmt.Sprintf(pick([]string{
		"Can we go over the %s after standup?",
		"I left a couple of comments on the %s.",
		"Has anyone shared the %s with the team yet?",
		"I'll bring the %s to our next meeting.",
		"Thanks for sending the %s over.",
		"Please check the %s before we wrap up.",
	}, number), pick(subjects, number/uint64(len(subjects))))
}

func phrases() map[string][][]string {
	return map[string][][]string{
		"knowledge_articles": {
			{"Getting started with ", "Troubleshooting ", "A guide to ", "Frequently asked questions about "},
			{
				"account recovery", "shared workspaces", "report exports", "delivery notifications",
				"invoice approvals", "document retention", "project templates",
			},
		},
		entityTicket: {
			{"Unable to ", "Need help to ", "How to ", "Repeated error trying to "},
			{
				"download an invoice", "change a billing address", "invite a colleague", "open a shared folder",
				"reset a password", "update an order", "cancel a subscription",
			},
		},
		entityIssue: {
			{"Incorrect ", "Missing ", "Duplicate ", "Stale "},
			{"labels", "links", "dates", "entries", "totals"},
			{
				" on the dashboard", " in the export", " after a refresh", " in preview mode", " in the activity feed",
			},
		},
	}
}

func defaultPhrases() [][]string {
	return [][]string{
		{"Review ", "Update ", "Prepare ", "Finalize ", "Share "},
		{
			"release notes", "project estimates", "onboarding guide", "meeting agenda", "training schedule",
			"delivery checklist", "quarterly forecast",
		},
	}
}
