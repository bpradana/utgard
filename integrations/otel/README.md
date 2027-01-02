# Utgard for OpenTelemetry

Count decoy requests and detections with your meter provider.

## Install

Use Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/otel
```

## Example

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/otel"
	"go.opentelemetry.io/otel/metric"
)

func NewEngine(cfg utgard.Config, provider metric.MeterProvider) (*utgard.Engine, error) {
	observer, err := adapter.New(provider)
	if err != nil {
		return nil, err
	}

	cfg.Observer = observer

	engine, err := utgard.New(cfg)
	if err != nil {
		return nil, err
	}

	return engine, adapter.RegisterStats(provider, engine)
}
```

| Metric | Attributes | Meaning |
|---|---|---|
| `utgard.requests` | `utgard.decoy`, `http.response.status_code` | Requests that a decoy answered |
| `utgard.signals` | `utgard.signal` | Detections |
| `utgard.dropped_events` | | Events that never reached the observer |
| `utgard.store.degraded` | | 1 while the shared store fails |

A nil provider uses the global one. There are no spans: events are delivered after the request, so they have no trace to join.

[Utgard](../../README.md) · [MIT license](LICENSE)
