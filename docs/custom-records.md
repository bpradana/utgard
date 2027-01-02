# Your own records

The built-in source knows users, services, settings and audit events. If your product is about something else, give Utgard records that fit.

## A small example

A source answers two questions: *how many?* and *what is number n?*

```go
package decoys

import (
	"errors"
	"fmt"
	"time"

	"github.com/bpradana/utgard"
)

var errKind = errors.New("unknown kind")

// Shipments is a source with one kind of record.
type Shipments struct{}

func (Shipments) Count(kind string) (uint64, error) {
	if kind != "shipments" {
		return 0, errKind
	}

	return 480, nil
}

func (Shipments) Record(kind string, index uint64) (utgard.Record, error) {
	if kind != "shipments" {
		return utgard.Record{}, errKind
	}

	sent := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC).Add(time.Duration(index) * 97 * time.Minute)

	return utgard.Record{Fields: []utgard.Field{
		{Name: "tracking_number", Value: fmt.Sprintf("NT%08d", 48_210_377+index*13)},
		{Name: "weight_kg", Value: float64(index%90+5) / 10},
		{Name: "delivered", Value: index%7 != 0},
		{Name: "sent_at", Value: sent},
	}}, nil
}
```

```go
utgard.Config{
	Secret: secret,
	Source: Shipments{},
	Decoys: []utgard.Decoy{{Path: "/api/internal/shipments", Kind: "shipments", ID: 1}},
}
```

Utgard adds the `id` and the `api_key`, writes the JSON and does the paging.

## Rules for a good source

- **Same question, same answer.** Record 7 must look the same on every visit and every replica. Calculate values from the index, and do not use the current time or a random generator without a fixed seed.
- **Invent everything.** Never copy customer data, not even "anonymized". Use names of no real company, and a domain that you own or one under `.internal`.
- **Make it yours.** Mix your secret into the values. Otherwise every copy of your code shows the same records.
- **Stay ready for parallel requests.** Utgard calls the source from many requests at once.

A value can be a string, number, bool, `nil`, `time.Time`, a list of these, or a `utgard.Ref`. A `Ref{Kind: "users", Index: 3}` becomes the ID of that record, so visitors can follow it to another decoy.

## A complete company

If you want staff, orders, invoices and projects that agree with each other, try [orgsim](../experimental/orgsim/README.md). It is experimental and can change at any time.
