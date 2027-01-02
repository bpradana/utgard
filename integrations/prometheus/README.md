# Utgard for Prometheus

Count decoy requests and detections.

## Install

Use Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/prometheus
```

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
| `utgard_store_degraded` | | 1 while the shared store fails |

Alert on `increase(utgard_signals_total{signal="decoy_key_used"}[5m]) > 0`. Labels never contain data of a visitor, so their number stays small. Serve the metrics on a private address, because they reveal which routes are decoys.

[Utgard](../../README.md) · [MIT license](LICENSE)
