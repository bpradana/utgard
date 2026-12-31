# Run more than one instance

First test a link issued by instance A on instance B. Both need matching keys, public path, enabled destinations and scenario revisions. Keep company configuration, generators, clocks and seeds consistent too.

| What should survive a change of instance? | What to configure |
|---|---|
| Following a short link | `WithLinkStore` with shared storage and matching engine configuration |
| Recognition of fake credentials and temporary decisions | `WithHoneytokenStore` and `WithDecisionStore` |
| Earlier steps and adaptive feedback | `WithInvestigationStore` with window support |
| Alert cooldowns and destination quotas | `alerts.Config.Store` |

[Redis setup](../integrations/redis.md) covers each storage role. Request and concurrency limits still apply per engine. A shared proxy can enforce a fleet-wide budget.

## If storage goes away

Alert workers temporarily use local counters, which can produce duplicate notifications. Investigation operations can fall back locally and report errors. Token or decision lookups may let requests continue. Monitor delivery failures and [storage events](../reference/events.md). Keep real authentication independent.

After recovery, check history on both replicas. Local fallback data is not copied into Redis automatically.
