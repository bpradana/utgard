# Utgard for OpenTelemetry

Attach decoy spans and measurements to your existing telemetry pipeline.

## Install

Use Go 1.26 or later. Run this in your application's module.

```sh
go get github.com/bpradana/utgard/integrations/otel@v0.2.0
```

## Example

Supply the providers your service already exports through.

```go
package monitoring

import (
	"github.com/bpradana/utgard"
	observer "github.com/bpradana/utgard/integrations/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

func Telemetry(traces trace.TracerProvider, meters metric.MeterProvider) utgard.Option {
	return utgard.WithObserver(observer.New(observer.Config{
		TracerProvider: traces,
		MeterProvider:  meters,
	}))
}
```

Add the returned option to the engine. Make a request inside an existing trace. Find the child span `utgard.request` with event `utgard.discovery`. Journey ID and depth are span attributes. Metrics use bounded dimensions such as outcome, method and resource.

Check `utgard.requests`, `utgard.continuations`, `utgard.rejections`, `utgard.duration` and `utgard.response.size`. Missing data often means the global providers used for nil fields have no exporter.

For a new OTLP metrics provider, call `observer.NewMeterProvider(ctx, "grpc", endpoint, false, headers, resource)` with a host and port. The HTTP option is `"http"`. Check the error, pass the provider above and call its Shutdown with a deadline when the service stops. Configure trace export separately.

[Utgard](../../README.md) · [Documentation](../../docs/README.md) · [MIT license](LICENSE)
