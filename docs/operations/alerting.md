# Notify someone about a visit

An observer can log every visit. The alerts worker groups repeats so a burst doesn't produce a message for every request. Supply at least one notifier, such as [Telegram](../integrations/telegram.md).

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
	engine, err := utgard.New(utgard.WithSecret(secret), utgard.WithObserver(worker))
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
| discovery | Successful entry, including HEAD | 15 min per client |
| deep | Successful continuation at depth 10 or greater | 30 min per journey |
| behavior | Newly crossed behavioral signal without its own alert kind | 15 min per signal and client |
| honeytoken_used | Recognized fake credential | 15 min per journey and client |
| traffic | At least 60 events in each of three completed minutes | 15 min |
| budget | Rejections in a completed five-minute window | One summary per reason and window |
| failure | Rendering failed | 10 min per status, scenario and resource |

The first ordinary continuation alone doesn't trigger a deep alert. Start with `p := alerts.DefaultPolicy()`, change `p.Depth` to 1 if needed and supply `Policy: p`. Event kinds and signal thresholds remain independent. Missing client IDs share a cooldown key.

Delivery is best effort. Defaults allow ten messages per destination per minute and queues of 256. Use `Config.Metric` to count `suppressed`, `event_drop`, `notification_drop`, `degraded`, `failed` and `delivered`. Check worker startup, identity, logger level and cooldowns before retrying. [Share counters](../integrations/redis.md) across replicas.
