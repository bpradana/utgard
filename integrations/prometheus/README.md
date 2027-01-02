# Utgard for Prometheus

Count decoy requests and detections.

## Install

You need Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/prometheus@v1.0.0-rc.2
```

Keep the version in the command, because Go does not pick a release candidate by itself.

## Example

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	metrics "github.com/bpradana/utgard/integrations/prometheus"
	"github.com/prometheus/client_golang/prometheus"
)

func NewEngine(cfg utgard.Config, registry prometheus.Registerer) (*utgard.Engine, error) {
	observer, err := metrics.New(registry)
	if err != nil {
		return nil, err
	}

	cfg.Observer = observer

	engine, err := utgard.New(cfg)
	if err != nil {
		return nil, err
	}

	return engine, metrics.RegisterStats(registry, engine)
}
```

| Metric | Labels | Meaning |
|---|---|---|
| `utgard_requests_total` | `decoy`, `status` | Requests that a decoy answered |
| `utgard_signals_total` | `signal` | Detections |
| `utgard_dropped_events_total` | | Events that never reached the observer |
| `utgard_dropped_critical_events_total` | | The critical ones among them. New after `v1.0.0-rc.2`. |
| `utgard_store_degraded` | | 1 while the shared store fails |

The first two are counters, updated by the observer. The last two come from `engine.Stats()` and exist only after `RegisterStats`.

**Check that it works.** Visit a decoy, and look for the counter at your metrics address:

```sh
curl -s http://127.0.0.1:9090/metrics | grep utgard_
```

**Useful queries:**

```text
sum by (signal) (increase(utgard_signals_total[1h]))     # what happened in the last hour
sum by (decoy) (rate(utgard_requests_total[5m]))         # which decoy is busy
increase(utgard_dropped_events_total[10m]) > 0           # events are lost
```

Alert on `increase(utgard_signals_total{signal="decoy_key_used"}[5m]) > 0`. Labels never contain data of a visitor, so their number stays small. Serve the metrics on a private address, because they reveal which routes are decoys.

`Config` has one `Observer`. To use this together with other integrations, [combine them](../../docs/alerts.md#several-destinations).

[Utgard](../../README.md) · [MIT license](LICENSE)
