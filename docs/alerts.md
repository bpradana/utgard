# Signals and alerts

Not every visit matters equally. This page helps you read a signal, decide what to do, and get it to the right place.

## When it rings

A decoy key was used. Breathe, and go through these steps:

1. **Was it us?** Ask about a security test, a scan or a curious colleague.
2. **Read the event.** Which client, which decoy did the key come from, and was it tried on a decoy or on a real route?
3. **Open your access log** and look for everything this client did, before and after. Utgard sees only decoys and its own keys.
4. **Check your sign-in.** Did this client get a 200 from a route that should have refused it?
5. **Was real data read?** If so, this is an incident, and your own process takes over.
6. **Decide whether to act:** close the hole, revoke a real token, or [block the client](blocking.md).
7. **Keep the logs** that show what happened, as your rules require.

**What it proves:** someone sent a key that exists only in your decoy. **What it does not prove:** that they got into your real app, that an account was taken over, or who they are.

## The signals

Severity tells you how fast to look. It does not tell you that someone is guilty.

| Signal | Severity | What happened | Can it be innocent? | First step |
|---|---|---|---|---|
| `decoy_key_used` | 🔴 Critical | A key from a decoy was sent | Rarely: your own tests, a secret scanner that tries keys, a colleague | The steps above |
| `key_shared_across_clients` | High | Two or more clients used the same key | Yes. It can be one visitor whose address changed, people who share a key, or strangers who opened the same record. | Compare times and behavior before you treat them as one |
| `exploration` | High | A client read three different records | A crawler or a scanner | Review the other requests of this client |
| `trap_started`, `trap_won` | High | Someone plays an optional [trap](../experimental/arcade/README.md) | A curious colleague | Watch for the key they won |
| `nonsense_probe` | Warning | A client asked for a path or an ID that we never showed | Scanners do this all day | Compare with your scheduled scans |
| `burst` | Warning | 10 decoy requests in 10 seconds | Scans and load tests | Compare with their times |
| `client_released` | Info | A colleague let a client back in with [`Release`](blocking.md#undo-a-block) | Check that it was on purpose. |
| `first_touch` | Info | A client reached a decoy for the first time in 72 hours | Often: a typo, a scanner | Nothing yet. Keep it in the log. |

Only `decoy_key_used` is a reasonable trigger for [automatic blocking](blocking.md), and even then not where many people share one address.

## What an event tells you

```go
utgard.Event{
	Time:     time.Date(2027, 1, 2, 9, 30, 0, 0, time.UTC),
	Signal:   utgard.SignalDecoyKeyUsed,
	Critical: true,
	Client:   "192.0.2.7",
	Method:   "GET",
	Decoy:    2, // The decoy they asked for, or 0 on a real route.
	Kind:     "services",
	Status:   200, // What the decoy answered, or 0 when your app did.
	Key: utgard.KeyOrigin{ // The key came from decoy 1, 30-day window 694, record 7.
		Decoy:  1,
		Window: 694,
		Record: 7,
	},
	Operation: "1.694.7", // The same for every client that used this key.
}
```

An event never contains a key, a path, a body, a query or a secret. It does contain `Client`, which is an IP address by default. Treat it as personal data if your rules say so.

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
| `Cooldown`: the same signal from the same client is sent once per | 15 minutes |
| `PerMinute`, below critical | 10 |
| `CriticalPerMinute`, counted separately | 10 |
| `QueueSize` | 256 |

Change a severity with `Severities`, or silence a signal with `Disabled`.

## Several destinations

`Config` has one `Observer`, so a second assignment replaces the first. To send events to logs, metrics *and* chat, call them one after the other:

```go
package decoys

import (
	"context"

	"github.com/bpradana/utgard"
)

// All returns an observer that passes each event to every given one.
func All(observers ...utgard.Observer) utgard.Observer {
	return utgard.ObserverFunc(func(ctx context.Context, event utgard.Event) {
		for _, observer := range observers {
			observer.Observe(ctx, event)
		}
	})
}
```

With the [Zap](../integrations/zap/README.md), [Prometheus](../integrations/prometheus/README.md) and [alerts](#send-alerts-to-your-chat) packages, that becomes:

```go
cfg.Observer = All(
	zapadapter.New(logger), // Everything, for later.
	metrics,                // From prometheus.New(registry).
	chat,                   // From alerts.New(…). It has its own queue, so it returns at once.
)
```

Events arrive one at a time and outside the request. A slow observer delays the others and can fill the queue, but it never delays a visitor.

## Where did my alert go?

```mermaid
flowchart LR
    A[Request] --> B[Detection queue]
    B --> C[Observer queue]
    C --> D[Your Observer]
    D --> E[Severity filter]
    E --> F[Alert queue]
    F --> G[Cooldown]
    G --> H[Rate limit]
    H --> I[Your chat]
```

Each step can stop a message. Each has its own counter:

| Counter | Meaning | What to do |
|---|---|---|
| `engine.Stats().DroppedEvents` | The detection or observer queue was full. The event is lost. | Make the observer faster, or raise `Limits.Events` |
| `engine.Stats().DroppedCritical` | The same for critical events, such as a used key. New after `v1.0.0-rc.2`. | Act at once: a used key was not reported. |
| none | The signal is in `Disabled` or below `MinSeverity` | Check your alert settings |
| `alerts.Stats().Dropped` | The alert queue was full | Your chat is slow or down. Raise `QueueSize`. |
| `alerts.Stats().Suppressed` | Cooldown: the same signal from the same client was sent a short time ago | Normal. Lower `Cooldown` if you miss something. |
| `alerts.Stats().Limited` | The rate limit was reached | Normal in a flood. Your logs still have every event that got this far. |
| `alerts.Stats().Failed` | The notifier returned an error | Check its credentials and its network |

The cooldown is for each client. If a second client uses the same key, you get a message about that one too, because they can be strangers. Someone who changes addresses all the time therefore sends you more messages, until `CriticalPerMinute` stops them.

**Next:** [Going to production](production.md)
