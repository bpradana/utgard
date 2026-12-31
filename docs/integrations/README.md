# Connect observers and notifications

Start with a working [HTTP integration](../integration.md). Each optional Go integration is a separate module requiring Go 1.26. From an application's existing workspace with an adjacent Utgard checkout, add just the modules you need.

```sh
root=$(cd ../utgard && pwd -P)
go work use "$root" "$root/integrations/zap" "$root/integrations/otel" "$root/integrations/telegram" "$root/integrations/redis"
go work edit -replace "github.com/bpradana/utgard@v0.1.0=$root"
```

After publication, use `go get github.com/bpradana/utgard/integrations/zap@latest` and repeat for each selected module. Release maintainers tag the core first, then each module separately, for example `integrations/zap/v0.1.0`. The CLI ships with the core.

## Choose signals

| Integration | Start here | Priority |
|---|---|---|
| OpenTelemetry | Use application SDK providers to export spans, security events and metrics | P0 |
| Zap | Pass a configured *zap.Logger for structured logs | P0 |
| Zerolog | Pass a zerolog.Logger for low-allocation JSON logs | P1 |
| Telegram | Connect the asynchronous worker below | P1 |

### Wire a service

This helper accepts an existing logger and uses the application's global OpenTelemetry providers. Initialize those providers first or pass explicit `TracerProvider` and `MeterProvider` fields. Without configured SDK providers the corresponding signals can be silent.

```go
package monitor

import (
    "os"
    "github.com/bpradana/utgard"
    "github.com/bpradana/utgard/alerts"
    utotel "github.com/bpradana/utgard/integrations/otel"
    "github.com/bpradana/utgard/integrations/telegram"
    utzap "github.com/bpradana/utgard/integrations/zap"
    "go.uber.org/zap"
)

func Open(secret string, logger *zap.Logger) (*utgard.Engine, *alerts.Engine, error) {
    sink, err := telegram.New(telegram.Config{
        BotToken: os.Getenv("BOT_TOKEN"), ChatID: os.Getenv("CHAT_ID"),
    })
    if err != nil { return nil, nil, err }
    policy := alerts.DefaultPolicy()
    policy.Depth = 12
    worker, err := alerts.New(alerts.Config{
        Service: "documents", Environment: "staging", Timezone: "Asia/Jakarta",
        Policy: policy, Notifiers: []alerts.Notifier{sink},
    })
    if err != nil { return nil, nil, err }
    engine, err := utgard.New(utgard.WithSecret(secret),
        utgard.WithObserver(utgard.Multi(utzap.New(logger), utotel.New(utotel.Config{}), worker)))
    if err != nil { return nil, nil, err }
    worker.Start()
    return engine, worker, nil
}
```

Mount the returned engine with your adapter. After stopping HTTP, call `worker.Close(ctx)` with a shutdown deadline, then flush the providers. To run without Telegram omit the worker and sink. Observers run synchronously on each matched request. Keep custom observers fast. The worker only counts and enqueues on that path. Use a protected [Prometheus registry](../observability.md) for independent traffic counts.

For Zerolog, add `../utgard/integrations/zerolog` to the workspace, import `utzero "github.com/bpradana/utgard/integrations/zerolog"` and replace `utzap.New(logger)` with `utzero.New(z)` where `z` is a configured `github.com/rs/zerolog.Logger`. Choose one logger to avoid duplicate records. Both loggers write discovery and invalid or expired references at debug, exploration at info, deep exploration and rate limits at warn, and rendering failures at error.

Look for `utgard.request` spans and events such as `utgard.exploration`. Supply the parent context through your middleware. Metrics include `utgard.requests`, `utgard.continuations`, `utgard.rejections`, `utgard.duration` (seconds) and `utgard.response.size` (bytes). Journey IDs appear in logs and spans only among these signals. Keep journey and depth out of metric dimensions. To run a separate exporter, call `utotel.NewMeterProvider(ctx, "grpc", "localhost:4317", true, nil, res)` with a resource, check the error, supply the result in Config and call its Shutdown on exit. Use TLS off localhost.

## Notification policy

Default settings use memory and UTC. Override individual fields on `alerts.DefaultPolicy()`. Each process has its own counters unless you set `Store: utredis.Store{Client: client}` with an existing go-redis v9 client and import `utredis "github.com/bpradana/utgard/integrations/redis"`. Replicas need the same service, environment, signing key, policy, clock and Redis database. Redis needs script execution and GET, INCRBY and PEXPIRE on `utgard:alerts:*`. Expiration starts with the first increment.

| Signal | Default decision |
|---|---|
| Discovery or first continuation | No individual alert |
| Successful journey at Depth 10 or higher | One per journey per DepthCooldown (30 minutes) |
| TrafficThreshold 60 matched requests in each of TrafficWindows 3 completed minutes | One summary per TrafficCooldown (15 minutes) |
| Rate or concurrency rejection | One count per reason per completed BudgetWindow (5 minutes) |
| Rendering failure | Immediately, then silence the same scenario, resource and status for FailureCooldown (10 minutes) |

Traffic includes rejected requests. Fixed windows use Unix time and counters are batched every 250 ms, so requests near boundaries can shift buckets. The engine event name `deep_exploration` always starts at 10 even when notification depth changes. Delivery is best effort. Each destination allows MaxPerMinute (10) notifications per calendar minute. QueueSize defaults to 256 per queue. Cooldowns apply before delivery, so drops and failed sends can suppress repeats. The fallback on store errors uses local memory for five seconds. During outages replicas may miss counts or duplicate alerts.

Provide a concurrency-safe `Metric func(string, time.Duration)` to track delivered, failed, degraded, suppressed, event_drop and notification_drop. Delivery durations include retries. Telegram accepts ThreadID, Timeout (5 seconds per attempt) and MaxAttempts (3, at most 5). Use a secret manager for tokens. Keep HTTP client URL logging off because the Bot API URL contains the token. A deep alert includes the first product/version token of the untrusted User-Agent when recognized. Use a restricted chat. A journey is a link chain and cannot authenticate a visitor.
