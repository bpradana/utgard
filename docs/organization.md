# Give your scenarios a shared company

Imagine opening a message and looking up its sender in HR. The name and employee ID should agree. Utgard generates both records from a shared identity.

Try `utgard organization --preset enterprise --profile logistics --seed demo --json`. The preset chooses scenarios. The profile supplies company defaults. Here you get enterprise routes with a logistics workforce.

```mermaid
graph LR
    Team --> Employee
    Employee --> Device
    Employee --> Message
    Conversation --> Message
    Project --> Repository --> Build --> Deployment
    Order --> Invoice --> Receipt
```

These are data relationships. The links a visitor can follow depend on the enabled scenarios.

## Try a complete company

From the repository root, inspect the [example organization](../examples/organization.yaml) and audit all 32 built-in scenarios against it.

```sh
go run ./cmd/utgard organization --organization examples/organization.yaml --seed demo --json
go run ./cmd/utgard audit --all --deep --strict --organization examples/organization.yaml --seed demo
```

The example uses 850 employees across three offices. Customers and suppliers are external records. All enabled scenarios share one workforce. Changing the profile leaves the selected routes alone.

Use a single trusted YAML or JSON document up to 64 KiB. The [organization schema](../schema/organization.schema.json) supports editor validation. Utgard also checks calendar feasibility, range ordering and duplicate names at startup. Use fictional data and keep the default `example.invalid` domain or supply a domain you control.

## Customize the defaults

Every section is optional. Start with the [profile defaults](organization/profiles.md), then supply the fields you need. An explicit `--profile` selects the base profile even when the file names another one. Explicit values in the file override the selected profile's defaults.

| Setting | Default | Effect |
|---|---|---|
| `workforce.teamSize` | 6–6 | Set inclusive `min` and `max` between 1 and 64. The final team can be smaller. The `teams` list supplies names. |
| `workforce.managementLevels` | 2 | Choose 1–8 reporting levels. At 1, employees report directly to the director. |
| `workforce.turnoverRate` | About 0.25 | Fraction of members selected for eventual departure. Directors and leads stay employed. |
| `workforce.promotionRate` | 1 | Fraction of eligible, employed members selected for promotion after at least one year. |
| `business.customers`, `business.suppliers`, `business.activeProjects` | 0 each | Set each count independently up to 1,000,000. Zero leaves that collection uncapped. Each project has two repositories. |
| `communications.participantCount` | 5–5 | Set inclusive `min` and `max` between 2 and 32. Participation is limited by the workforce size. |
| `communications.vocabulary` | Resolved profile | Select any supported industry profile for conversation topics. |
| `communications.topics` | Vocabulary defaults | Supply a nonempty list of fictional topics to replace the built-in choices. |

Rates range from 0 to 1. They control seeded selections per eligible person. Actual counts depend on the seed, roster and observation date. Set a rate to 0 to disable that event. Within each list of departments, teams, locations or topics, use distinct names of up to 128 bytes. Utgard ignores case and surrounding spaces when checking duplicates.

In Go, pass `utgard.WithOrganizationFS(os.DirFS("examples"), "organization.yaml")` or construct `utgard.Organization` with `utgard.Workforce`, `utgard.Business` and `utgard.Communications`. Use `utgard.SizeRange` for both ranges. The two rates are `*float64` values so an explicit zero differs from an omitted setting. Inspect a copy with `engine.Organization()`.

Use the same configuration and `WithOrganizationSeed` across replicas to preserve identities during link-key rotation. For repeatable tests, also fix the synthetic date with `WithReferenceTime` or the CLI's `--at` option.

## Further reading

1. [Choose a profile](organization/profiles.md) and supply fictional details.
2. [Share identities](organization/shared-identities.md) between records.
3. [Set working days](organization/business-calendar.md) and inspect older records.
4. [Audit the result](scenarios/testing.md).
