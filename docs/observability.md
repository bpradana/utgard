# Observe a deployment

## Wire a registry

Use this setup to count requests even when your logger samples events. You need Go 1.26 and a Prometheus registry served by your application.

- **Local checkout** — Follow [local development](integration.md#local-development), including the core version replacement. Run `go work use ../utgard/integrations/prometheus` from the application directory.
- **Published release** — Run `go get github.com/bpradana/utgard/integrations/prometheus` from your Go module.

Pass the same registry that your metrics endpoint exposes. Create the observer once at startup. Registering it twice with the same registry returns an error.

```go
package monitor

import (
    "github.com/bpradana/utgard"
    utmetrics "github.com/bpradana/utgard/integrations/prometheus"
    "github.com/prometheus/client_golang/prometheus"
)

func NewEngine(secret string, registry *prometheus.Registry) (*utgard.Engine, error) {
    observer, err := utmetrics.New(registry)
    if err != nil {
        return nil, err
    }
    return utgard.New(
        utgard.WithSecret(secret),
        utgard.WithObserver(observer),
    )
}
```

Mount the engine and request `/api/admin` once. Look for `utgard_requests_total` on your protected metrics endpoint. If you also want logs, replace `observer` in `WithObserver` with `utgard.Multi(observer, utgard.Slog(slog.Default()))` and import `log/slog`. Each observer runs in sequence on the request path.

## Interpret events

| Outcome | Meaning |
|---|---|
| discovery | A client requested an entry path |
| honeytoken_used | A stored synthetic credential was presented |
| method_not_allowed | Unsupported method on a reserved route |
| history_failed | Shared history unavailable, using local fallback |
| state_failed | Temporary decision storage failed |
| exploration | A valid continuation at depth 1 or 2 |
| sustained_exploration | Depth 3 through 9 |
| deep_exploration | Depth 10 or higher |
| invalid_reference | Failed authentication, invalid state or unavailable scenario revision |
| expired | Valid state with elapsed lifetime |
| rate_limited | Rate or concurrency capacity exhausted |
| render_failed | Encoding failure, oversized response or recovered panic |

Use `utgard_signals_total` to count threshold crossings and `utgard_limits_total` for rejections by reason. Client-level reasons are `client_rate` and `client_concurrency`. Global reasons are `rate` and `concurrency`. See [client summaries and history](organization.md#investigate-activity).

The alerts observer sends a discovery alert on first contact with a 15-minute cooldown per client. Honeytoken reuse has an independent cooldown per journey and client. Depth alerts default to ten transitions and accept thresholds from one. Destination caps and queue limits still apply.

Restrict access to logs and traces containing journey IDs. A shared link can represent multiple people. Avoid recording raw links, query strings, cookies or request bodies in surrounding instrumentation.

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
