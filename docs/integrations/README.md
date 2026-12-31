# Connect observers and notifications

An observer receives an event each time Utgard handles a request. For example, when a client follows its first link, the event is `exploration` at depth 1. You can log that event, count it, or send it to a notification worker.

## Choose signals

| I want to… | Use |
|---|---|
| See events in my existing Go logs | `utgard.Slog(slog.Default())` from the [Go example](../../README.md#add-to-a-go-service) |
| Keep my existing structured logger | Zap or Zerolog |
| Trace generation time and export metrics | OpenTelemetry |
| Count requests and rejections in Prometheus | [Prometheus setup](../observability.md) |
| Receive a message when a journey goes deep | [Telegram notification policy](#notification-policy) |
| Share alert cooldowns across replicas | Redis |

## Install the modules

Start with a working [HTTP integration](../integration.md). Each optional integration is a separate Go module requiring Go 1.26. The example below uses Zap, OpenTelemetry and Telegram.

For a **local checkout**, follow [local development](../integration.md#local-development), including the core version replacement. From your application directory, add the three modules to your workspace.

```sh
go work use ../utgard/integrations/zap
go work use ../utgard/integrations/otel
go work use ../utgard/integrations/telegram
```

For a **published release**, run `go get github.com/bpradana/utgard/integrations/zap` and repeat with `otel` and `telegram`. Add `redis` only if you want shared counters.

## Wire a service

Set `BOT_TOKEN` and `CHAT_ID` for a test chat before starting the worker. The example sends real messages when a threshold is reached.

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

Mount the returned engine with your HTTP adapter. During shutdown, stop the HTTP server first, call `worker.Close(ctx)` with a deadline, then flush your telemetry providers. For logs and traces alone, omit the Telegram client and worker.

## Check the logs

Follow the first link in a decoy response. Look for `event=exploration` and `depth=1`. Both loggers use the following levels.

| Level | Events |
|---|---|
| Debug | Discovery, invalid references and expired links |
| Info | Exploration and sustained exploration |
| Warn | Deep exploration, honeytoken use and rate limits |
| Error | Rendering and decision storage failures |

**Using Zerolog?** Add the `zerolog` module, import `utzero "github.com/bpradana/utgard/integrations/zerolog"` and replace `utzap.New(logger)` with `utzero.New(z)`. Pass your existing `zerolog.Logger` as `z`. Choose one logger to avoid duplicates.

Observers run in sequence on the request path. Keep callbacks short. The notification worker queues delivery in the background.

## Check OpenTelemetry

Look for an `utgard.request` span containing an event such as `utgard.exploration`. Pass the parent context through your middleware to connect the span to the incoming trace.

- Count traffic with `utgard.requests`, `utgard.continuations` and `utgard.rejections`.
- Measure generation time with `utgard.duration` in seconds and response size with `utgard.response.size` in bytes.
- Use logs or traces to inspect individual journeys. Keep journey IDs and depth out of metric labels.

If the application needs its own exporter, call `utotel.NewMeterProvider(ctx, "grpc", "localhost:4317", true, nil, res)` with a resource. Check the error and pass the result as `MeterProvider` in `utotel.Config`. Call `Shutdown` on exit. The example uses plaintext on loopback. Use TLS for remote collectors.

## Notification policy

The example sets the depth threshold to 12. The table shows the defaults you get from `alerts.DefaultPolicy()`. The `deep_exploration` event always starts at depth 10, even if you change when Telegram sends a message.

| Signal | Default decision |
|---|---|
| Discovery or first continuation | No individual alert |
| Successful discovery | One per client per DiscoveryCooldown (15 minutes) |
| Honeytoken use | One per journey and client per DiscoveryCooldown |
| Successful request at depth 10 or higher | One per journey per DepthCooldown (30 minutes) |
| At least 60 matched requests in each of three consecutive minutes | One summary per TrafficCooldown (15 minutes) |
| Rate or concurrency rejection | One count per reason per completed BudgetWindow (5 minutes) |
| Rendering failure | Immediately, then silence the same scenario, resource and status for FailureCooldown (10 minutes) |

The traffic rule includes rejected requests. Counts of 60, 59 and 90 in three minutes stay silent because the second minute fell short. Counters are batched every 250 ms, so requests near a minute boundary can fall in an adjacent window.

## Share cooldowns across replicas

The default store uses local memory and timestamps use UTC. With two replicas, each can send the same alert. To coordinate them, add the `redis` module and import `utredis "github.com/bpradana/utgard/integrations/redis"`.

Set `Store: utredis.Store{Client: client}` in `alerts.Config` using your go-redis v9 client. Use the same service, environment, encryption key, policy and Redis database on every replica. Keep their clocks synchronized.

Alert counters use GET and a transaction containing SET NX with an expiry and INCRBY on `utgard:alerts:*`. No script permissions are needed. Shared history uses RPUSH, LTRIM, PEXPIRE and LRANGE. See [investigations](../organization.md#investigate-activity). Expiration starts at the first increment. On a store error, the worker uses local memory for five seconds. Counts may split and messages may repeat during an outage.

## Diagnose missing alerts

- **Suppression.** The destination limit defaults to 10 messages per minute. Cooldowns begin before delivery. A failed send or a full queue can suppress a repeat.
- **Backlog.** Each queue holds 256 items by default. Provide a concurrency-safe `Metric func(string, time.Duration)` to track `event_drop`, `notification_drop`, `suppressed`, `degraded`, `delivered` and `failed`. Delivery time includes retries.
- **Delivery.** Telegram defaults to three attempts with five seconds per attempt. Set `MaxAttempts` up to five and use `ThreadID` to target a topic.

Store the bot token in a secret manager. Disable request URL logging on the Telegram client because the URL contains the token. Use a restricted chat. The product and version in a deep alert come from a client-supplied user agent and can be forged.
