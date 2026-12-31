# Utgard for Prometheus

Export visit counts, rejection rates and request duration from a private metrics endpoint.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard/integrations/prometheus@v0.2.0
```

## Example

This helper creates a dedicated registry so you can serve metrics on an internal listener.

```go
package monitoring

import (
	"net/http"

	"github.com/bpradana/utgard"
	metrics "github.com/bpradana/utgard/integrations/prometheus"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func Metrics() (utgard.Observer, http.Handler, error) {
	reg := prometheus.NewRegistry()
	observer, err := metrics.New(reg)
	if err != nil {
		return nil, nil, err
	}
	return observer, promhttp.HandlerFor(reg, promhttp.HandlerOpts{}), nil
}
```

Pass the observer to `WithObserver`. Mount the handler at `/metrics` on your private monitoring mux. After one discovery, look for `utgard_requests_total{outcome="discovery"}`. If registration fails, check whether you already registered these collectors.

Use `sum by (reason) (rate(utgard_limits_total[5m]))` to see admission pressure. `utgard_rejections_total` counts all observed statuses of 400 or higher. `utgard_signals_total` counts newly crossed signals. The inflight gauge samples at completion.

The [dashboard](../../docs/dashboard.json) includes request rates and p95 duration and depth. The [example rule](../../docs/alerts.yml) fires after the five-minute rejection rate exceeds five per second for ten minutes. Tune it against ordinary traffic.

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
