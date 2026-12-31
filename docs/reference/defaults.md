# What happens with only a secret?

The Go engine chooses `minimal`. The CLI starts with `all`. This table describes a fresh Go engine.

| Request path | Initial scenario |
|---|---|
| `/api/admin`, `/api/v0` | organizations |
| `/api/v0/openapi.json` | organizations, rendered as OpenAPI |
| `/api/debug` | observability |
| `/api/config` | configuration |
| `/api/backups` | backups |
| `/api/exports` | exports |
| `/api/v0/resources/{ref}` | Destination stored in the encrypted link |

| Setting | Default |
|---|---|
| Journey lifetime | 24 hours from discovery |
| Profile | enterprise, 480 employees, UTC, USD, weekdays 08–17 |
| Email domain | `example.invalid` |
| Client identity | Opaque peer IP reference when available |
| Engine admission | 50/s, burst 100, 32 simultaneous generators |
| Identified client | 5/s, burst 10, four simultaneous generators |
| Response limit | 8,192 bytes |
| Local activity | 24 hours, 64 rows per client, 10,000 clients, 100,000 rows total |
| Rolling summary | 15 minutes |
| Token and decision store | Process memory, up to 65,536 entries |
| Observation sinks, notifications, adaptation, token issuance, active responses | Disabled until configured |

See [HTTP details](http-behavior.md), [signal thresholds](../investigations/behavioral-signals.md), [notification defaults](../operations/alerting.md) and [options](configuration.md).

[Notifications](notifications.md) start at Info when configured. Standard and critical delivery limits are 10 and 5 per destination per minute. Queue sizes are 256 and 32 respectively. See [alert policy](../operations/alerting.md).
