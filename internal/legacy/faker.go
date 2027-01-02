package utgard

import (
	"fmt"
	"math/rand/v2"

	"github.com/brianvoe/gofakeit/v7"
)

// Only expose reviewed, bounded generators to scenario files. In particular,
// avoid template evaluation and externally routable contact details.
func fakerFields() map[string]func(*gofakeit.Faker) string {
	return map[string]func(*gofakeit.Faker) string{
		"faker.name":       (*gofakeit.Faker).Name,
		"faker.first_name": (*gofakeit.Faker).FirstName,
		"faker.last_name":  (*gofakeit.Faker).LastName,
		"faker.username":   (*gofakeit.Faker).Username,
		"faker.email": func(f *gofakeit.Faker) string {
			return fmt.Sprintf("member-%012x@example.invalid", f.Uint64()>>16)
		},
		"faker.company":          func(f *gofakeit.Faker) string { return f.LastName() + " & " + f.LastName() },
		"faker.job_title":        (*gofakeit.Faker).JobTitle,
		"faker.city":             (*gofakeit.Faker).City,
		"faker.country":          (*gofakeit.Faker).Country,
		"faker.language":         (*gofakeit.Faker).Language,
		"faker.time_zone":        (*gofakeit.Faker).TimeZone,
		"faker.currency":         (*gofakeit.Faker).CurrencyShort,
		"faker.product_name":     (*gofakeit.Faker).ProductName,
		"faker.product_category": (*gofakeit.Faker).ProductCategory,
		"faker.material":         (*gofakeit.Faker).ProductMaterial,
		"faker.color":            (*gofakeit.Faker).Color,
		"faker.book_title":       (*gofakeit.Faker).BookTitle,
		"faker.book_genre":       (*gofakeit.Faker).BookGenre,
		"faker.app_name":         (*gofakeit.Faker).AppName,
		"faker.app_version":      (*gofakeit.Faker).AppVersion,
		"faker.file_extension":   (*gofakeit.Faker).FileExtension,
		"faker.mime_type":        (*gofakeit.Faker).FileMimeType,
		"faker.word":             (*gofakeit.Faker).Word,
		"faker.sentence":         func(f *gofakeit.Faker) string { return businessText(entityMessagingMessages, f.Uint64()) },
	}
}

func registerFaker(generators map[string]Generator) {
	for name, generate := range fakerFields() {
		generators[name] = func(seed uint64) string {
			// New(0) uses entropy. Explicit PCG keeps even zero reproducible.
			// No global RNG or shared generator state across requests.
			return generate(gofakeit.NewFaker(rand.NewPCG(seed, seed), false))
		}
	}
}

// Combine a resource-specific task with a subject from the same domain.
func businessText(entity string, seed uint64) string {
	pick := func(options ...string) string {
		n := uint64(len(options))
		result := options[seed%n]
		seed /= n

		return result
	}

	switch entity {
	case entityMessagingMessages:
		topic := pick("handover notes",
			"weekly report",
			"rollout checklist",
			"updated schedule",
			"staffing plan",
			"delivery estimate",
			"budget draft",
			"review summary")

		return fmt.Sprintf(pick("Can we go over the %s after standup?",
			"I left a couple of comments on the %s.",
			"Has anyone shared the %s with the team yet?",
			"I'll bring the %s to our next meeting.",
			"Thanks for sending the %s over.",
			"Please check the %s before we wrap up."), topic)
	case "knowledge_articles":
		return pick("Getting started with ",
			"Troubleshooting ",
			"A guide to ",
			"Frequently asked questions about ") +
			pick("account recovery",
				"shared workspaces",
				"report exports",
				"delivery notifications",
				"invoice approvals",
				"document retention",
				"project templates")
	case entitySupportTickets:
		return pick("Unable to ",
			"Need help to ",
			"How to ",
			"Repeated error trying to ") +
			pick("download an invoice",
				"change a billing address",
				"invite a colleague",
				"open a shared folder",
				"reset a password",
				"update an order",
				"cancel a subscription")
	default:
		return projectText(entity, pick)
	}
}

func projectText(entity string, pick func(...string) string) string {
	switch entity {
	case entityProjectsIssues:
		return pick("Incorrect ",
			"Missing ",
			"Duplicate ",
			"Stale ") +
			pick("labels",
				"links",
				"dates",
				"entries",
				"totals") +
			pick(" on the dashboard",
				" in the export",
				" after a refresh",
				" in preview mode",
				" in the activity feed")
	default:
		return pick("Review ",
			"Update ",
			"Prepare ",
			"Finalize ",
			"Share ") +
			pick("release notes",
				"project estimates",
				"onboarding guide",
				"meeting agenda",
				"training schedule",
				"delivery checklist",
				"quarterly forecast")
	}
}
