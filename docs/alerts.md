# Signals and alerts

Not every visit matters equally. This page helps you read a signal, decide what to do, and get it to the right place.

## What to do when it rings

| Signal | Severity | What it may be | First step |
|---|---|---|---|
| `decoy_key_used` | 🔴 Critical | Someone took a fake key and tried it | Look at everything this client did on **real** routes. Check how they got in. |
| `key_shared_across_clients` | High | One visitor with several addresses, or several visitors who found the same record | Look at each client with this `Operation`. Compare times and behavior before you treat them as one. |
| `exploration` | High | A person or a tool that reads record after record | Review the other requests of this client. |
| `trap_started`, `trap_won` | High | Someone plays an optional [trap](../experimental/arcade/README.md) | Watch for the key they won. |
| `nonsense_probe` | Warning | A scanner that tests how you answer nonsense | Compare with your scheduled scans. |
| `burst` | Warning | A tool | Compare with scans and load tests. |
| `client_released` | Info | A colleague let a client back in with [`Release`](blocking.md#undo-a-block) | Check that it was on purpose. |
| `first_touch` | Info | Anything: a scanner, a colleague, a typo | Nothing yet. Keep it in the log. |

Before you wake someone up, rule out your own tools: security scans, uptime checks and the colleague who read this page.

## What an event tells you

```go
utgard.Event{
	Signal:    "decoy_key_used",
	Critical:  true,
	Client:    "192.0.2.7",
	Decoy:     2,           // The decoy they asked for, or 0 on a real route.
	Status:    200,         // What the decoy answered, or 0 when your app did.
	Key:       {1, 694, 7}, // The key came from decoy 1, 30-day window 694, record 7.
	Operation: "1.694.7",   // The same for everyone who used this key.
}
```

An event never contains a key, a body, a query or a secret. It does contain `Client`, which is an IP address by default. Treat it as personal data if your rules say so.

## Send alerts to your chat

A raw observer sees every event. For people, use the `alerts` package. It sorts by severity, groups repeats and limits the rate, so a noisy scanner cannot flood your phone.

```go
package decoys

import (
	"context"
	"log"

	"github.com/bpradana/utgard/alerts"
)

type logNotifier struct{}

func (logNotifier) Send(_ context.Context, alert alerts.Alert) error {
	log.Printf("%s from %s. %s", alert.Event.Signal, alert.Event.Client, alert.Guidance)

	return nil
}

func NewAlerts() (*alerts.Engine, error) {
	return alerts.New(alerts.Config{
		Notifiers:   []alerts.Notifier{logNotifier{}},
		Service:     "shop",
		Environment: "production",
		MinSeverity: alerts.Warning, // Leave first_touch to the logs.
	})
}
```

Set the result as `Config.Observer`. When your service stops, close the Utgard engine first and the alert engine second, so that waiting alerts still go out.

For Telegram, use the [ready-made notifier](../integrations/telegram/README.md).

### Send alerts somewhere else

`Notifier` has one method, `Send`. Implement it for Slack, e-mail, PagerDuty or your own webhook. Return when the context ends, and return an error when delivery fails.

### Defaults

| Setting | Default |
|---|---|
| `Cooldown`: the same signal from the same client or operation is sent once per | 15 minutes |
| `PerMinute`, below critical | 10 |
| `CriticalPerMinute`, counted separately | 10 |
| `QueueSize` | 256 |

Change a severity with `Severities`, or silence a signal with `Disabled`.

## Several destinations

Call them one after the other:

```go
Observer: utgard.ObserverFunc(func(ctx context.Context, event utgard.Event) {
	metrics.Observe(ctx, event)
	alerting.Observe(ctx, event)
}),
```

Events arrive one at a time and outside the request. A slow observer delays other events, but never a visitor.
