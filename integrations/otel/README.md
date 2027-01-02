# Utgard for OpenTelemetry

Count decoy requests and detections with your meter provider.

## Install

You need Go 1.26 or later.

```sh
go get github.com/bpradana/utgard/integrations/otel@v1.0.0-rc.2
```

Keep the version in the command, because Go does not pick a release candidate by itself.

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
| `utgard.dropped_critical_events` | | The critical ones among them. New after `v1.0.0-rc.2`. |
| `utgard.store.degraded` | | 1 while the shared store fails |

The first three are counters, and the last one is a gauge.

- A nil provider uses the global one.
- **Metrics only.** There are no spans. Events are delivered after the request, so they have no trace to join.
- Your code owns the provider. At shutdown, close the engine first and then call the provider's `Shutdown`, so the last counts are exported.
- To check that it works, visit a decoy and look for `utgard.requests` in your collector.

`Config` has one `Observer`. To use this together with other integrations, [combine them](../../docs/alerts.md#several-destinations).

[Utgard](../../README.md) · [MIT license](LICENSE)
