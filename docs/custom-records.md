# Your own records

The built-in source knows users, services, settings and audit events. If your product is about something else, give Utgard records that fit.

## An example with two kinds

A source answers two questions: *how many?* and *what is number n?* This one has shipments, and each shipment has a driver:

```go
package decoys

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/bpradana/utgard"
)

var errRecord = errors.New("unknown kind or record")

const (
	shipments, drivers = 480, 24
)

// Freight is a small invented freight company.
type Freight struct {
	Seed []byte // Secret random bytes. Every deployment gets its own company.
}

func (Freight) Count(kind string) (uint64, error) {
	switch kind {
	case "shipments":
		return shipments, nil
	case "drivers":
		return drivers, nil
	default:
		return 0, errRecord
	}
}

func (f Freight) Record(kind string, index uint64) (utgard.Record, error) {
	count, err := f.Count(kind)
	if err != nil || index >= count {
		return utgard.Record{}, errRecord
	}

	if kind == "drivers" {
		return f.driver(index), nil
	}

	return f.shipment(index), nil
}

func (f Freight) driver(index uint64) utgard.Record {
	return utgard.Record{Fields: []utgard.Field{
		{Name: "badge", Value: fmt.Sprintf("D-%04d", f.number("badge", index)%10_000)},
		{Name: "on_duty", Value: f.number("duty", index)%4 != 0},
	}}
}

func (f Freight) shipment(index uint64) utgard.Record {
	start := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)

	return utgard.Record{Fields: []utgard.Field{
		{Name: "tracking_number", Value: fmt.Sprintf("NT%08d", f.number("tracking", index)%100_000_000)},
		{Name: "weight_kg", Value: float64(f.number("weight", index)%90+5) / 10},
		{Name: "driver_id", Value: utgard.Ref{Kind: "drivers", Index: f.number("driver", index) % drivers}},
		{Name: "sent_at", Value: start.Add(time.Duration(index) * 97 * time.Minute)},
	}}
}

// number returns the same number for the same seed, name and index.
func (f Freight) number(name string, index uint64) uint64 {
	mac := hmac.New(sha256.New, f.Seed)
	fmt.Fprintf(mac, "%s %d", name, index)

	return binary.BigEndian.Uint64(mac.Sum(nil))
}
```

```go
utgard.Config{
	Secret: secret,
	Source: Freight{Seed: seed},
	Decoys: []utgard.Decoy{
		{Path: "/api/internal/shipments", Kind: "shipments", ID: 1},
		{Path: "/api/internal/drivers", Kind: "drivers", ID: 2},
	},
}
```

A visitor can now open a shipment and follow its driver:

```text
GET /api/internal/shipments?page_size=1
  {"data":[{"id":"abf48f0f-…","tracking_number":"NT90745486","weight_kg":2.3,"driver_id":"8709c9cf-…","sent_at":"2026-03-01T08:00:00Z"}], …}

GET /api/internal/drivers/8709c9cf-…
  {"id":"8709c9cf-…","badge":"D-3159","on_duty":true}
```

The `Ref` became an ID, and it leads somewhere because `drivers` has a decoy too. Without that decoy, it would be an ID that nobody can open.

Utgard adds the `id` to every record, adds an `api_key` to single records of a decoy with `Issues`, writes the JSON and does the paging. Do not return these two fields yourself.

## What a value can be

| Go type | In the JSON |
|---|---|
| `string`, `bool`, `nil` | the same |
| `int`, `int64`, `uint64`, `float64` | a number |
| `time.Time` | text such as `"2026-03-01T08:00:00Z"` |
| `utgard.Ref` | the ID of that record |
| `[]any` with these values inside | a list |

Nothing else works: no `int32`, no `[]string`, no maps and no structs. Convert them first. With an unsupported value, the visitor gets a 404, so open each kind once in a test.

## Rules for a good source

- **Same question, same answer.** Record 7 must look the same on every visit and every replica. Calculate values from the index, and do not use the current time or a random generator without a fixed seed.
- **Invent everything.** Never copy customer data, not even "anonymized". Use names of no real company, and a domain that you own or one under `.internal`.
- **Make it yours.** Mix a secret into the values, as above. Otherwise every copy of your code shows the same records. Keep this seed when you rotate the engine's secret, and visitors will still see the same company.
- **Be quick.** The visitor waits for `Count` and `Record`. Do not call a database or another service.
- **Stay ready for parallel requests.** Utgard calls the source from many requests at once.

## A complete company

If you want staff, orders, invoices and projects that agree with each other, try [orgsim](../experimental/orgsim/README.md). It is experimental and can change at any time.

**Next:** [Signals and alerts](alerts.md)
