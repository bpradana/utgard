# Synthetic organizations and client behavior

The engine resolves one fictional organization at startup. The enterprise, commerce and platform presets select different departments and scenario graphs. Run these commands to inspect a repeatable example entirely in memory.

```sh
utgard organization --preset enterprise --seed demo --json
utgard graph --preset enterprise
utgard audit --all --deep --strict --seed ci
utgard simulate --preset enterprise --adaptive --steps 100 --seed ci
```

## Choose a business profile

Use `WithOrganizationProfile` or `--profile` to choose business defaults independently of the route preset. Supply `WithOrganization` or a profile document to override the defaults.

| Profile | Employees | Example team |
|---|---:|---|
| enterprise | 480 | Procurement |
| commerce | 288 | Storefront |
| platform | 144 | Reliability |
| logistics | 720 | Dispatch |
| financial-services | 360 | Settlements |

The logistics profile uses Singapore time and SGD. Financial services uses London time and GBP. Other profiles default to UTC and USD. Local calendars accept weekday numbers and closure dates. Departments, teams and locations are generated from the supplied lists.

Employees belong to groups of six led by a manager. Projects reference two repositories, each with four builds. A failed build blocks its rollout. Orders and invoices share customer and contract identities. A cancelled order has a void invoice. Use the deep audit to check these relationships after changing a profile.

## Customize the organization

```go
engine, err := utgard.New(
    utgard.WithSecret(secret),
    utgard.WithPreset("enterprise"),
    utgard.WithOrganization(utgard.Organization{
        Name: "Meridian Operations",
        Currency: "IDR",
        Timezone: "Asia/Jakarta",
        Departments: []string{"Engineering", "Finance", "Operations"},
    }),
    utgard.WithClientConcurrency(4),
    utgard.WithAdaptiveBehavior(true),
)
```

Use fictional inputs only. Email defaults to example.invalid. Set EmailDomain only for a domain you own. WithOrganizationSeed lets replicas keep the same synthetic identities through link key rotation. Share the same seed, profile, scenario revisions and reference date across replicas. Without a seed, rotating the active key changes synthetic identities.

Alternatively, pass WithOrganizationFS(files, "company.yaml") with a trusted fs.FS such as embed.FS or fstest.MapFS. The CLI accepts --organization with a YAML or JSON path. Keep the profile outside the scenario directory. This example uses the same fields as the Go options above.

```yaml
profile: enterprise
employees: 144
startHour: 8
endHour: 17
holidays: ["2025-01-01", "2026-01-01"]
name: Meridian Operations
currency: IDR
timezone: Asia/Jakarta
departments: [Engineering, Finance, Operations]
teams: [Runtime, Operations]
locations: [Harbor Point, North Campus]
workdays: [1, 2, 3, 4, 5]
established: "2023-01-01"
emailDomain: example.invalid
```

Use WithReferenceTime or --at 2030-01-01 for a fixed timeline. New journeys use the current clock. Historical records use the organization’s establishment date (default 2023-01-01) as an anchor. Set it before the reference date. Follow `recent` for a fresh daily collection and `previous_day` to browse earlier days. The work calendar uses the organization timezone and Go weekday numbers from Sunday (0) to Saturday (6). Seeded CLI previews use 2026-01-01 unless overridden. Encrypted links carry the reference instant. Use `WithClock` to inject the investigation and live observation clock. Real time still controls link expiry. Timestamps use UTC even when the organization operates in another time zone.

## Share entities across packs

A resource's entity selects the identity for its fields. A field can refer to another entity at the same page index. The organization is a singleton. Department indices wrap at the configured department count. For example, a ticket can link to the same employee shown by HR.

```yaml
tickets:
  entity: ticket
  fields:
    id: {generator: uuid}
    assigned_to: {entity: employee, generator: faker.name}
    assignee_id: {entity: employee, generator: uuid}
    contact: {entity: employee, generator: employee.email}
    status: {generator: enum, values: [open, closed]}
    created_at: {generator: timestamp}
  dated: [closed]
  related: [hr.employees, projects.projects]
```

A shared entity uses the generator as its attribute key, so the same generator on the same entity and index yields the same value. Enums and timestamps use the field name. Without an entity, ordinary fields are seeded by route, scenario, resource, page and field name. Dated statuses add a corresponding field such as closed_at between creation and the reference instant.

Related targets must exist in the catalog. Disabled destinations are skipped. The first enabled target receives the `related` link. Additional destinations have names such as `crm.leads`. Enable `WithAdaptiveBehavior(true)` to select the primary link on new journeys. Per-client feedback counts offers, successful continuations and cross-scenario transitions. Counts halve every five minutes and expire after fifteen minutes of inactivity. Repeated visits can prioritize an unseen destination. Otherwise the engine scores each candidate by visits plus transitions divided by the square root of one plus offers.

`Event.Offered`, `Event.Related`, `Event.Selection` and `Event.Score` explain the result. The encrypted journey carries its preference, preserving earlier links. A custom `WithNavigationPolicy` receives enabled scenario names and a snapshot of their feedback. Return an enabled name. Invalid choices, panic or unavailable feedback use declared order. Keep callbacks fast and concurrency-safe.

## Investigate activity

Use an opaque ClientID obtained from a verified host identity. See [identity and policy](production.md#client-identity-and-response-policy). Unidentified calls do not create history. ClientSummary(ctx, id) summarizes the last 15 minutes of activity independently of the history ring. ClientHistory(ctx, id, limit) reads recent activities in chronological order. A zero limit returns the retained stream. Both return an error if shared storage failed, alongside any local fallback data.

```go
report, err := engine.Investigate(ctx, clientID)
if err != nil {
    return err
}
previous, current := engine.Compare(clientID, report.Activity, time.Now())
```

Each journey contains steps with opaque parent references, elapsed time, request gaps and a missing-parent count. A missing parent can result from retention limits or a link crossing client identities. `Replay(clientID, rows, at)` reconstructs activity up to a timestamp without invoking response hooks. `Compare` returns two adjacent fifteen-minute summaries of the supplied history. Replay and comparison can only use retained evidence. Inspect `report.Summary` for independent live counters.

WithOnSignal receives a context, ClientSummary and Signal as a threshold is crossed. Keep callbacks quick and concurrency safe. Signals describe observations. Only an explicit host response policy can affect real traffic.

| Signal | Default |
|---|---|
| first_touch | First successful discovery |
| broad_discovery | 3 different entry routes in 5 minutes |
| repeated_discovery | 5 distinct new journeys in 5 minutes |
| cross_scenario | 3 scenarios in 15 minutes |
| sustained_exploration / deep_exploration | Depth 3 / 10 |
| honeytoken_used | Recognized credential |
| cross_client_credential | Recognized credential with a different identified issuer |
| systematic_enumeration | Five next-page visits to previously unseen entities |
| repeated_traversal | Three revisits |
| focused_exploration | Five entities in one scenario |
| invalid_references / budget_pressure | 5 invalid links / 5 rejected admissions in one minute |

WithThresholds overrides counts. Existing journey-depth alerts retain their independent policy. Additional behavioral alerts use the discovery cooldown per client and signal. For shared addresses these signals may represent several people. Client limits apply before the engine-wide budget. The four default per-client generation slots are separate from the delay pool.

History contains configured route names, journeys, resources, signal inputs, link preferences and outcomes. It excludes headers, user agents, credentials, bodies and raw request paths. The local store uses at most 10,000 clients, 64 records per client and 100,000 records total. Records expire after 24 hours and are removed on subsequent access. WithHistoryLimits changes the defaults. The separate rolling window keeps per-second counts and up to 512 distinct observation keys per client. `HistoryTruncated` indicates fewer retained records than counted events. `Incomplete` flags distinct-key overflow or current storage errors. The client cap can evict entire windows. Saturated tracking slots emit `history_dropped`. `Evidence` provides each signal’s count, threshold and duration. For a credential reuse event, compare `OriginRef` to `engine.ClientRef(id)` using the issuing secret.

For shared history, pass WithInvestigationStore(redis.Store{Client: client}). Configure a dedicated Redis database and memory budget. Redis uses one capped list per client with an inactivity TTL and a separate expiring counter snapshot. Custom history stores can implement `WindowStore` to share counters. Otherwise counters stay local. Queries filter out records older than the retention period. The client count and global event limits apply to the local store only. Durability across Redis restarts depends on the operator's Redis configuration. Utgard writes no local state files. Shared-store failures emit history_failed and fall back to bounded memory. Fallback records are local and are not replayed into Redis.
