# orgsim

The built-in records are enough for a tripwire. But a visitor who stays will follow the links: who placed this order, who owns that customer, who is their manager? `orgsim` invents **a whole company** that has answers.

It is an optional record source for [Utgard](../../README.md). It simulates staff, projects, orders, invoices, builds and messages. Records refer to each other and agree on names, totals and dates.

**Experimental.** This module stays at v0. Any release can change or remove it. Utgard works without it.

| | Built-in source | orgsim |
|---|---|---|
| Record kinds | 4 | 90 |
| Setup | none | an industry and a size, or your own file |
| Good for | tripwires | visitors who look around for longer |
| Stability | part of v1 | experimental |

## Try it

You need Go 1.26 or later.

```sh
mkdir company-demo && cd company-demo
go mod init example.com/demo
go get github.com/bpradana/utgard/experimental/orgsim@v0.1.1
```

Save this as `main.go`:

```go
package main

import (
	"context"
	"encoding/hex"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/experimental/orgsim"
)

func main() {
	secret, err := hex.DecodeString(os.Getenv("UTGARD_SECRET"))
	if err != nil {
		log.Fatal(err)
	}

	company, err := orgsim.New(orgsim.Config{
		Secret:       secret,
		Reference:    time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), // The day you deploy.
		Organization: orgsim.Organization{Profile: "commerce", Employees: 90},
	})
	if err != nil {
		log.Fatal(err)
	}

	engine, err := utgard.New(utgard.Config{
		Secret: secret,
		Source: company,
		Decoys: []utgard.Decoy{
			{Path: "/api/internal/orders", Kind: "order", ID: 1},
			{Path: "/api/internal/customers", Kind: "customer", ID: 2},
			{Path: "/api/internal/employees", Kind: "employee", ID: 3},
		},
		Observer: utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
			if event.Signal != "" {
				log.Printf("%s from %s", event.Signal, event.Client)
			}
		}),
	})
	if err != nil {
		log.Fatal(err)
	}

	app := http.NotFoundHandler() // Your application.
	log.Fatal(http.ListenAndServe("127.0.0.1:8081", engine.Middleware(app)))
}
```

```sh
go mod tidy
UTGARD_SECRET="$(openssl rand -hex 32)" go run .
```

Now follow one order through the company. The answers are shortened, and your company has other names:

```text
GET /api/internal/orders?page_size=1
  {"id":"9b62304e-…","customer_id":"bd24bc6e-…","status":"cancelled","shipping":"express", …}

GET /api/internal/customers/bd24bc6e-…
  {"id":"bd24bc6e-…","employee_id":"7d8dd5f7-…","owner":"Ethan Swift","status":"customer", …}

GET /api/internal/employees/7d8dd5f7-…
  {"id":"7d8dd5f7-…","display_name":"Ethan Swift","job_title":"Director of Engineering", …}
```

An ID leads somewhere only if you also have a decoy for that kind.

## Industries

| `Profile` | Employees by default | Teams |
|---|---|---|
| `enterprise` (default) | 480 | Operations, Procurement, Systems, Payroll |
| `platform` | 144 | Runtime, Reliability, Delivery, Data |
| `commerce` | 288 | Storefront, Merchandising, Returns, Payments |
| `logistics` | 720 | Dispatch, Fleet, Customs, Warehousing |
| `financial-services` | 360 | Treasury, Settlements, Compliance, Risk |

## Before you use it

- Give every replica the same `Config`. Another secret, reference time or organization gives other records.
- Set `Reference` to the day you deploy, and then leave it. Records are created up to that day. Statuses follow the clock.
- Keep this `Secret` when you rotate the engine's secret. Otherwise visitors see another company.
- Use only fictional names, and an email domain that you own or a reserved one.

## Record kinds

There are 90 built-in kinds from 32 scenarios. Start with one of these, or print them all with `company.Kinds()`:

| Area | Kinds |
|---|---|
| People | `employee`, `department`, `organizations_teams`, `hr_reviews`, `hr_benefits` |
| Sales | `customer`, `order`, `invoice`, `crm_leads`, `crm_opportunities`, `marketplace_products` |
| Engineering | `project`, `projects_issues`, `service`, `build`, `deployments_rollouts`, `infrastructure_instances`, `observability_alerts` |
| Messages and files | `messaging_conversations`, `email_threads`, `document`, `knowledge_articles`, `exports_files` |
| Support and logistics | `support_tickets`, `shipment`, `parcel`, `warehouses_warehouses`, `inventory_stocks` |

Collections are finite. `Employees` and `Business` set their sizes:

| Setting | Sets the number of | Default |
|---|---|---|
| `employees` | employees, reviews, devices | by profile, 144 to 720 |
| `business.customers` | customers, leads, subscriptions | one for each employee |
| `business.activeProjects` | projects; each has 2 repositories and 8 builds | one for 6 employees |
| `business.records` | orders, documents, conversations and most other kinds | 4 for each employee |

`commit`, `contract`, `payment`, `repository` and `supplier` appear in references, but have no records of their own.

## Change the company or add kinds

`LoadOrganization` reads a YAML or JSON file such as [organization.yaml](examples/organization.yaml). `Config.Scenarios` takes a file system with files such as [museum.yaml](examples/museum.yaml). The [schemas](schema) give completion in editors.

Two resources with the same `entity` are one kind. Their fields are merged. Core adds the `id` field.

Check your changes in a test:

```go
if report := company.DeepAudit(); len(report.Findings) > 0 {
	t.Error(report.Findings)
}
```

`Audit` checks references, shared values and the order of times. `DeepAudit` also checks business facts on five days of the next year.

## Limits

- Lists follow the record index, not the creation time. Dates in a list are therefore not in order.
- Names and cities come from the word lists of `gofakeit`. Someone who knows those lists can recognize them. The small `builtin` source does not have this weakness.
