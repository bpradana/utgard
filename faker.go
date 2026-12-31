package utgard

import (
	"fmt"
	"math/rand/v2"

	"github.com/brianvoe/gofakeit/v7"
)

// Only expose reviewed, bounded generators to scenario files. In particular,
// avoid template evaluation and externally routable contact details.
var fakerFields = map[string]func(*gofakeit.Faker) string{
	"faker.name":             (*gofakeit.Faker).Name,
	"faker.first_name":       (*gofakeit.Faker).FirstName,
	"faker.last_name":        (*gofakeit.Faker).LastName,
	"faker.username":         (*gofakeit.Faker).Username,
	"faker.email":            func(f *gofakeit.Faker) string { return fmt.Sprintf("member-%012x@example.invalid", f.Uint64()>>16) },
	"faker.company":          (*gofakeit.Faker).Company,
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
	"faker.sentence":         func(f *gofakeit.Faker) string { return f.LoremIpsumSentence(8) },
}

func registerFaker(generators map[string]Generator) {
	for name, generate := range fakerFields {
		generators[name] = func(seed uint64) string {
			// New(0) uses entropy. Explicit PCG keeps even zero reproducible.
			// No global RNG or shared generator state across requests.
			return generate(gofakeit.NewFaker(rand.NewPCG(seed, seed), false))
		}
	}
}
