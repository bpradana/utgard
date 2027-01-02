# Going to production

Take four steps, and do not hurry from one to the next.

## 1. Prepare

- [ ] **Paths are free.** `engine.Routes()` overlaps with nothing in your router, your access logs or your partners' clients. [Find a free spot](choosing-decoys.md#find-a-free-spot)
- [ ] **The secret is real.** At least 32 random bytes (`openssl rand -hex 32`), from your secret store, used for nothing else.
- [ ] **Every replica has the same secret** and the same configuration.
- [ ] **Behind a proxy, `Identify` is set.** Otherwise every visitor has the same address. [Get it right](blocking.md#get-identify-right)
- [ ] **Utgard is outside your sign-in,** and inside your access log. [Middleware order](frameworks.md#middleware-order)
- [ ] **`engine.Warnings()` is empty,** or you know why not. Log it at startup.
- [ ] **Metrics and alerts are connected.** [Watch the watcher](#watch-the-watcher)
- [ ] **`Decide` is not set.**

## 2. Try it in staging

- [ ] **Your real routes still work.** Run your normal tests.
- [ ] **Decoys look right.** You [compared them](matching-your-api.md#compare) with real answers.
- [ ] **The alert arrives.** Use a decoy key yourself, on a decoy and on a real route.
- [ ] **A broken alert hurts nobody.** Stop your chat or log target. Requests stay fast.
- [ ] **A broken Redis hurts nobody.** Stop it. Requests stay fast, and `utgard_store_degraded` becomes 1.
- [ ] **The cost is fine.** Measure your own latency with and without the middleware.

## 3. Watch in production

- [ ] **Start with a few replicas,** then the rest.
- [ ] **Compare errors and latency** with the day before.
- [ ] **Tell your team,** at least those who answer alerts. Agree on [what to do when it rings](alerts.md#when-it-rings).
- [ ] **Look at who visits** for some weeks. Move a decoy that your own tools keep hitting.

## 4. Block, if you want to

- [ ] **You trust the signals** after these weeks.
- [ ] **Blocks are short.** An hour is a good start.
- [ ] **Everyone on call can undo one.** [Undo a block](blocking.md#undo-a-block)

You do not have to do this step. Many teams only want the alarm.

To remove Utgard at any time, take the middleware out. It leaves nothing behind in your app.

## Start and stop

Create one engine at startup. At shutdown, go from the outside to the inside, and give each step its own time. With one shared deadline, a slow HTTP server would leave nothing for the last alerts.

```go
package decoys

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

func Stop(server *http.Server, engine *utgard.Engine, chat *alerts.Engine) error {
	return errors.Join(
		within(20*time.Second, server.Shutdown), // Finish the open requests.
		within(5*time.Second, engine.Close),     // Deliver waiting events.
		within(5*time.Second, chat.Close),       // Deliver waiting alerts.
		// Now close Redis, and flush your logs and metrics.
	)
}

func within(limit time.Duration, stop func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	return stop(ctx)
}
```

Your platform must wait at least as long as the sum. Kubernetes waits 30 seconds by default, so raise `terminationGracePeriodSeconds` a little.

## Several replicas

The same secret is enough for identical records, IDs and keys, and for noticing a decoy key on every replica. A visitor can switch replicas on every click and notice nothing.

What replicas *remember* is different. Each one counts visits and blocks clients by itself, unless they share [Redis](../integrations/redis/README.md). With Redis:

- Blocks and releases reach the other replicas within about 10 seconds, not at once.
- When Redis fails, replicas continue on their own.
- **Give Utgard its own Redis, with a memory limit and the eviction policy `volatile-lru`.** Its data grows with the number of visitors to decoys. In a Redis that also holds your sessions, a flood of visitors could push those out.

## Change the secret

Change it after a leak, or when someone who knew it leaves. Otherwise leave it alone.

```go
Secret:          current,
PreviousSecrets: [][]byte{old},
```

| | After the change |
|---|---|
| Names, IDs and keys that visitors see | All new. This is visible to someone who comes back. |
| Old links (UUID and prefixed IDs) | Still open their record |
| Old links with `integer` IDs | Can point to another record |
| Old decoy keys | Still recognized, and still open their decoy until they are too old |
| Who visited before, and who used which key | Forgotten. Counting starts again. |
| **Active blocks and throttles** | **Forgotten** |
| `SetEnforcement(ctx, false)` | Forgotten, so **blocking is on again** |
| Open [arcade](../experimental/arcade/README.md) games | End |

Keep the old secret for at least 60 days. Keep it longer if you want to recognize older keys. During a rolling deployment, replicas briefly disagree.

Whoever has the secret can recognize every decoy and every key. Protect it like a password.

## Watch the watcher

| Metric | Worry when |
|---|---|
| `utgard_signals_total{signal="decoy_key_used"}` | it increases at all |
| `utgard_dropped_events_total` | it increases: your observer is too slow |
| `utgard_store_degraded` | it stays at 1: check Redis |

They come from the [Prometheus integration](../integrations/prometheus/README.md). Ready to import: [alert rules](alerts.yml) and a [Grafana dashboard](dashboard.json). Without Prometheus, read `engine.Stats()`. Keep the metrics on a private address, because they show which routes are decoys.

## Memory

Everything Utgard keeps in your process has a limit. You can change it in [`Limits`](configuration.md#limits).

| What | Limit |
|---|---|
| Remembered clients | 65,536. The one not seen for the longest time goes first. Each has up to 6 small entries. |
| Waiting events | 1,024 in each of 4 places: two queues (detection and observer), each with a lane for ordinary and for critical events |
| Waiting alerts, with the `alerts` package | 256 ordinary and 256 critical |
| Entries in Redis | **No limit from Utgard.** They expire after at most 60 days. Set a limit in Redis. |

These are numbers of entries and not bytes. Logging, metrics and chat libraries use their own memory on top.

## When something looks wrong

| You see | Look at |
|---|---|
| `DroppedEvents` increases | A slow observer, a slow `Decide`, or a flood of decoy requests. [Where did my alert go?](alerts.md#where-did-my-alert-go) |
| `DroppedCritical` increases | The same causes, but the use of a decoy key was not reported |
| `Degraded` stays true | Redis: is it reachable, does it answer within 250 ms, does the user have [the permissions](../integrations/redis/README.md#what-is-stored)? |
| Every visitor has the same address | You are behind a proxy. Set [`Identify`](blocking.md#get-identify-right). |
| Critical alerts again and again | Your own tests or scanners, or many people behind one address |
| A decoy gives the answer of your app | [My decoy returns my app's own 404](faq.md#problems) |
| Real users are refused | [Undo a block](blocking.md#undo-a-block), then check `Identify` |
| No alerts at all | [Where did my alert go?](alerts.md#where-did-my-alert-go) |
