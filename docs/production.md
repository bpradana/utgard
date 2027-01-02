# Going to production

## Checklist

- [ ] **Paths are free.** `engine.Routes()` overlaps with nothing in your router, your access logs or your partners' clients.
- [ ] **The secret is real.** At least 32 random bytes, from your secret store, used for nothing else.
- [ ] **Every replica has the same secret** and the same configuration.
- [ ] **Decoys look right.** You [compared them](matching-your-api.md#compare) with real answers.
- [ ] **`engine.Warnings()` is empty,** or you know why not. Log it at startup.
- [ ] **Behind a proxy, `Identify` is set.** Otherwise every visitor has the same address.
- [ ] **Utgard is outside your sign-in.** Otherwise your sign-in answers first, and nobody sees the decoys.
- [ ] **Someone gets the alert.** You used a decoy key yourself and the message arrived.
- [ ] **Your team knows,** at least those who answer alerts.
- [ ] **`Decide` is not set yet.** Watch first, and [block](blocking.md) later.

## Start and stop

Create one engine at startup. When you stop, let the HTTP server finish, and then close the engine so waiting events still go out:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

err := errors.Join(server.Shutdown(ctx), engine.Close(ctx))
```

To remove Utgard, take the middleware out. It leaves nothing behind in your app.

## Several replicas

The same secret is enough for identical records, IDs and keys. A visitor can switch replicas on every click and notice nothing.

Signals and blocks are different: each replica remembers only what it saw itself. Add [Redis](../integrations/redis/README.md) to share them. When Redis fails, replicas continue on their own.

## Change the secret

Put the old secret in `PreviousSecrets` and the new one in `Secret`:

```go
Secret:          current,
PreviousSecrets: [][]byte{old},
```

Old links and stolen keys are then still recognized. Keep the old one for at least 60 days, because a key is valid for up to two 30-day windows.

What visitors see does change: names, IDs and keys are new. So rotate only when you need to, for example after a leak. During a rolling deployment, replicas briefly disagree. With `integer` IDs, an old number can point to another record.

Whoever has the secret can recognize every decoy and every key. Protect it like a password.

## Watch the watcher

| Metric | Worry when |
|---|---|
| `utgard_signals_total{signal="decoy_key_used"}` | it increases at all |
| `utgard_dropped_events_total` | it increases: your observer is too slow |
| `utgard_store_degraded` | it stays at 1: check Redis |

They come from the [Prometheus integration](../integrations/prometheus/README.md). Ready to import: [alert rules](alerts.yml) and a [Grafana dashboard](dashboard.json). Without Prometheus, read `engine.Stats()`. Keep the metrics on a private address, because they show which routes are decoys.

## Memory

Utgard remembers up to 65,536 clients and 1,024 waiting events. It forgets the client it has not seen for the longest time. You can change both in [`Limits`](configuration.md#limits).
