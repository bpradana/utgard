# Engine defaults

The Go engine chooses `minimal`. The CLI starts with `all`. The Go library requires explicit routes. Pass `WithDefaultRoutes()` to reserve the following demo paths, or use `WithRoutes` to choose your own.

With the built-in catalog, the CLI’s `all` preset starts at `analytics`, the first scenario alphabetically. The table shows the Go defaults for `minimal`.

| Request path | Initial scenario |
|---|---|
| `/api/admin`, `/api/v0` | organizations |
| `/api/v0/openapi.json` | organizations, rendered as OpenAPI |
| `/api/debug` | observability |
| `/api/config` | configuration |
| `/api/backups` | backups |
| `/api/exports` | exports |
| `/api/v0/resources/{ref}` | Short reference to encrypted journey state |

| Setting | Default |
|---|---|
| Journey lifetime | 24 hours from discovery, 15 minutes of entry reuse per identified client and route |
| JSON shape | Automatic by organization seed, classic in the CLI |
| Profile | enterprise, 480 employees, UTC, USD, weekdays 08–17 |
| Email domain | `example.invalid` |
| Client identity | Opaque peer network reference (IPv4 /32, IPv6 /64) when available |
| Engine admission | 50/s, burst 100, 32 simultaneous generators |
| Identified client | 5/s, burst 10, four simultaneous generators |
| Response limit | 8,192 bytes |
| Local activity | 24 hours, 64 rows per client, 10,000 clients, 100,000 rows total |
| Rolling summary | 15 minutes |
| Link, token and decision stores | Separate process memory pools, 65,536 entries each |
| Observation sinks, notifications, adaptation, token issuance, active responses | Disabled until configured |

See [HTTP details](http-behavior.md), [signal thresholds](../investigations/behavioral-signals.md), [notification defaults](../operations/alerting.md) and [options](configuration.md).

[Notifications](notifications.md) start at Info when configured. Standard and critical delivery limits are 10 and 5 per destination per minute. Queue sizes are 256 and 32 respectively. See [alert policy](../operations/alerting.md).
