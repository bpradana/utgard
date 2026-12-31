package otel

import (
	"testing"
	"time"

	hp "github.com/bpradana/utgard"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestSignals(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := trace.NewTracerProvider(trace.WithSpanProcessor(recorder))
	r := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(r))

	ctx, parent := tp.Tracer("test").Start(t.Context(), "parent")
	defer parent.End()

	observer := New(Config{tp, mp})
	observer.Observe(ctx, hp.Event{Timestamp: time.Now(), Kind: "history_failed"})
	observer.Observe(ctx, hp.Event{Timestamp: time.Now(), Status: 200, Kind: "deep_exploration", Depth: 15, Journey: "private"})

	spans := recorder.Ended()
	if len(spans) != 1 || !spans[0].Parent().Equal(parent.SpanContext()) || len(spans[0].Events()) != 1 {
		t.Fatal("trace")
	}

	var out metricdata.ResourceMetrics
	if err := r.Collect(ctx, &out); err != nil || len(out.ScopeMetrics) == 0 {
		t.Fatal("metrics", err)
	}
}
