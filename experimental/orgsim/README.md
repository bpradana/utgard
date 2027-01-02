# orgsim

`orgsim` is an optional record source for [Utgard](../../README.md). It simulates one fictional company with staff, projects, orders, invoices, builds and messages. Records refer to each other and agree on names, totals and dates.

**Experimental.** This module stays at v0. Any release can change or remove it. Utgard works without it.

```go
company, err := orgsim.New(orgsim.Config{
	Secret:       secret,
	Organization: orgsim.Organization{Profile: "commerce", Employees: 90},
})
if err != nil {
	log.Fatal(err)
}

engine, err := utgard.New(utgard.Config{
	Secret: secret,
	Source: company,
	Decoys: []utgard.Decoy{
		{Path: "/api/internal/employees", Kind: "employee", ID: 1},
		{Path: "/api/internal/invoices", Kind: "invoice", ID: 2},
	},
})
```

[example_test.go](example_test.go) is a complete program.

## Before you use it

- Give every replica the same `Config`. Another secret, reference time or organization gives other records.
- Set `Reference` to the day you deploy, and then leave it. Records are created up to that day. Statuses follow the clock.
- Keep this `Secret` when you rotate the engine's secret. Otherwise visitors see another company.
- Use only fictional names, and an email domain that you own or a reserved one.

## Record kinds

There are 90 built-in kinds from 32 scenarios. `Kinds()` lists them. Common ones are `employee`, `customer`, `order`, `invoice`, `project`, `build`, `document` and `support_tickets`.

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
