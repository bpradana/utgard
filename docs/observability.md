# See who visited a decoy

Start with a single request. Add `utgard.WithObserver(utgard.Slog(slog.Default()))` to your engine and import `log/slog`. Run [the logging example](integration.md), open the entry, and follow a link.

| Look for | What you learn |
|---|---|
| `Kind` and `Status` | Did discovery succeed or did the request fail? |
| `Journey` and `Depth` | Did someone follow a link from an earlier response? |
| `Scenario` and `Resource` | What did they open? |
| `Signals` | Which measurements just crossed a threshold? |
| `BudgetReason` | Which capacity limit rejected the request? |

Slog writes events at Info with the host client ID and user agent cleared. Use `ClientRef` to correlate requests. A custom `ObserverFunc` still receives the original event. Keep raw URLs and authorization headers out of surrounding access logs.

## Choose where events go

Use `utgard.WithObserver(utgard.Multi(logger, metrics, worker))` with observers you've initialized. Each call to `WithObserver` replaces the prior observer. Multi invokes them in order on the request goroutine. Keep callbacks fast. Use the asynchronous [alerts worker](operations/alerting.md) for notifications.

See [all event kinds](reference/events.md), [connect a monitoring tool](integrations/README.md) or [investigate a client](investigations.md).
