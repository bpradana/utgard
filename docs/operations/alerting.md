# Notify someone about a visit

For a local exercise, [observe two clients](../getting-started.md#observe-two-clients) using `utgard serve --scenario messaging --observe`. An observer can log every visit. The alerts worker groups repeats so a burst doesn't produce a message for every request. Supply at least one notifier, such as [Telegram](../integrations/telegram.md).

This helper connects a notifier to a new engine. The caller owns the returned worker.

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

func Start(secret string, sink alerts.Notifier) (*utgard.Engine, *alerts.Engine, error) {
	worker, err := alerts.New(alerts.Config{
		Service:     "catalog",
		Environment: "staging",
		Notifiers:   []alerts.Notifier{sink},
	})
	if err != nil {
		return nil, nil, err
	}
	engine, err := utgard.New(utgard.WithDefaultRoutes(), utgard.WithSecret(secret), utgard.WithObserver(worker))
	if err != nil {
		return nil, nil, err
	}
	worker.Start()
	return engine, worker, nil
}
```

Stop accepting requests and wait for handlers to finish before calling `worker.Close(ctx)` with a deadline. Check the returned error. Use `utgard.Multi` to keep a logger alongside the worker.

## Default notification policy

| Kind | When it qualifies | Suppression |
|---|---|---|
| discovery | Entry request, including HEAD and rejected methods except OPTIONS | 15 min per client |
| exploration | First HTTP 200 GET continuation at any depth | Once per client and journey until journey expiry |
| deep | Successful continuation at depth 10 or greater | 30 min per journey |
| behavior | Newly crossed behavioral signal without its own alert kind | 15 min per signal and client |
| honeytoken_used | Recognized fake credential | 15 min per journey and client |
| traffic | At least 60 matched requests in each of three completed minutes | 15 min |
| budget | Rejections in a completed five-minute window | One summary per reason and window |
| failure | Rendering failed | 10 min per status, scenario and resource |

The first successful follow sends a Warning with `Alert.Signal` set to `first_exploration`. It has its own suppression key. Keep the default deep threshold of 10 to receive that later milestone independently. Clients with no known identity share a first-follow key per journey. Reusing a link from another known identity qualifies separately. Shared suppression across replicas requires a shared alert store. Queue and destination limits still apply.

## Choose what reaches your team

Start with [the notification reference](../reference/notifications.md). To receive only credential alerts, set `MinSeverity: alerts.Critical` with the default priorities. For a wider selection, replace the worker configuration in the example above with this fragment.

```go
policy := alerts.DefaultPolicy()
policy.MaxPerMinute = 10
policy.CriticalMaxPerMinute = 5

worker, err := alerts.New(alerts.Config{
	Service:     "payments",
	Environment: "production",
	Timezone:    "Asia/Jakarta",
	Notifiers:   []alerts.Notifier{sink},
	Policy:      policy,
	MinSeverity: alerts.Warning,
	DisabledSignals: []utgard.Signal{"repeated_traversal"},
	SeverityOverrides: map[utgard.Signal]alerts.Severity{
		"systematic_enumeration": alerts.Critical,
	},
})
```

This omits routine first touches, silences repeated traversal and gives enumeration reserved capacity. To select specific signals, set `AllowedSignals` to a slice of signal names. An empty slice allows all. Disabled names always win. The minimum applies after overrides. Unknown names and invalid levels fail at startup.

Rendering and link storage failures raise separate High alerts. Each cooldown groups failures by status, scenario and resource. Zap and Zerolog log link, token and history storage failures at Error level.

Signal lists leave operational alerts alone. The minimum severity applies to those alerts too. Filtering happens before cooldowns and delivery quotas. Traffic totals count matched requests even when their alerts are filtered. Status-zero events such as history errors do not increment request totals. Investigations and active responses are independent.

## Delivery under load

Each destination has two counters per minute. Standard alerts have ten attempts and critical alerts have five. Each class has a separate input and delivery queue. `QueueSize` defaults to 256 per standard queue and `CriticalQueueSize` to 32 per critical queue. One sender prioritizes critical work between alerts. Ongoing delivery and retries can delay the next alert.

[Share counters](../integrations/redis.md) across replicas. Coordinate upgrades because destination keys now include the priority class. Keep policies consistent across replicas sharing cooldowns.

Use `Config.Metric` to distinguish `filtered`, `cooldown`, `standard_limited` and `critical_limited`. These replace the old generic suppression count. Queue overflow reports `event_drop` or `notification_drop` with a `critical_` prefix for the reserved queues. Watch `counter_drop` for exhausted aggregation capacity and `store_full` for exhausted local fallback storage. Track `degraded`, `failed` and `delivered` separately. Delivery is best effort. A failed send can still consume quota and cooldown.
