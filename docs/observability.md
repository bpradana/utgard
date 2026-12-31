# Observe a deployment

## Wire a registry

The optional Prometheus integration is a separate module requiring Go 1.26 or later. Start in your application directory after [setting up the consumer workspace](integration.md#local-development). For an unpublished checkout, run all three commands even if you originally chose net/http alone. The integration requires a versioned core dependency, so the workspace must resolve that version locally.

```sh
root=$(cd ../utgard && pwd -P)
go work use . "$root" "$root/integrations/prometheus"
go work edit -replace "github.com/bpradana/utgard@v0.1.0=$root"
```

For a published release, install the matching integration tag instead. The module path is `github.com/bpradana/utgard/integrations/prometheus`. Use a single observer per registry, then pass it to the engine. The host owns the protected metrics endpoint.

```go
// Use these imports in the application.
// utmetrics "github.com/bpradana/utgard/integrations/prometheus"
// "github.com/prometheus/client_golang/prometheus"
// "github.com/bpradana/utgard"
// In a startup function returning error, with secret and logger supplied:
registry := prometheus.NewRegistry()
observer, err := utmetrics.New(registry)
if err != nil {
    return err
}
engine, err := utgard.New(
    utgard.WithSecret(secret),
    utgard.WithObserver(utgard.Multi(observer, utgard.Slog(logger))),
)
if err != nil {
    return err
}
```

Use an existing application registry if it already serves metrics. Registering the same collectors twice returns an error. The logger here is a *slog.Logger. WithObserver replaces an earlier observer. Multi runs sinks sequentially. Apply sampling or rate limits to logs and keep callbacks short, including on rejected requests.

## Interpret events

| Outcome | Meaning |
|---|---|
| discovery | A client requested an entry path |
| exploration | A valid continuation at depth 1 or 2 |
| sustained_exploration | Depth 3 through 9 |
| deep_exploration | Depth 10 or higher |
| invalid_reference | Failed signature, invalid state or unavailable scenario revision |
| expired | Valid state with elapsed lifetime |
| rate_limited | Rate or concurrency capacity exhausted |
| render_failed | Encoding failure, oversized response or recovered panic |

Keep journey IDs in restricted logs only. They correlate links, not people. Avoid recording raw links, query strings, cookies or request bodies in surrounding instrumentation.

## Prometheus queries

Requests per second by outcome:

```promql
sum by (outcome) (rate(utgard_requests_total[5m]))
```

Fraction of matched requests carrying a validated continuation:

```promql
sum(increase(utgard_continuations_total[15m]))
/
clamp_min(sum(increase(utgard_requests_total[15m])), 1)
```

The counter increments on positive depth, even if a later render fails. The fraction measures traffic composition. It cannot identify unique visitors or prove malicious intent.

Generation p95 in seconds:

```promql
histogram_quantile(0.95, sum by (le) (rate(utgard_generation_duration_seconds_bucket[5m])))
```

Inspect utgard_response_bytes and utgard_journey_depth as histograms. The utgard_inflight_requests gauge samples at completion. Short peaks can be missed. The rejections counter includes all statuses at or above 400. Split outcomes before deciding to raise a limit.

Import [the Grafana dashboard](dashboard.json) with a Prometheus data source. Review [the alert rule](alerts.yml) against your normal rejection rate before enabling notifications.

See [integration setup](integrations/README.md) for structured logs, OpenTelemetry and Telegram.
