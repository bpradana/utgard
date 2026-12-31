// Package otel records Utgard spans, security events and metrics.
package otel

import (
	"context"
	"fmt"

	hp "github.com/bpradana/utgard"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// Config accepts application-owned providers.
type Config struct {
	TracerProvider trace.TracerProvider
	MeterProvider  metric.MeterProvider
}

// New records a span covering the generation interval and bounded metric dimensions.
func New(c Config) hp.Observer {
	if c.TracerProvider == nil {
		c.TracerProvider = otel.GetTracerProvider()
	}

	if c.MeterProvider == nil {
		c.MeterProvider = otel.GetMeterProvider()
	}

	t := c.TracerProvider.Tracer("utgard")
	m := c.MeterProvider.Meter("utgard")
	aux, _ := m.Int64Counter("utgard.auxiliary.events")
	count, _ := m.Int64Counter("utgard.requests")
	cont, _ := m.Int64Counter("utgard.continuations")
	reject, _ := m.Int64Counter("utgard.rejections")
	dur, _ := m.Float64Histogram("utgard.duration", metric.WithUnit("s"))
	size, _ := m.Int64Histogram("utgard.response.size", metric.WithUnit("By"))

	return hp.ObserverFunc(func(ctx context.Context, v hp.Event) {
		if v.Status == 0 {
			aux.Add(ctx, 1, metric.WithAttributes(attribute.String("utgard.event", v.Kind)))
			trace.SpanFromContext(ctx).AddEvent("utgard."+v.Kind, trace.WithTimestamp(v.Timestamp))

			return
		}

		method := v.Method
		switch method {
		case "GET", "HEAD", "POST", "PUT", "OPTIONS", "PATCH", "DELETE", "CONNECT", "TRACE":
		default:
			method = "_OTHER"
		}

		attrs := []attribute.KeyValue{attribute.String("utgard.event", v.Kind), attribute.String("utgard.scenario", v.Scenario), attribute.String("utgard.resource", v.Resource), attribute.String("utgard.budget.reason", v.BudgetReason), attribute.String("http.request.method", method), attribute.Int("http.response.status_code", v.Status)}
		_, span := t.Start(ctx, "utgard.request", trace.WithTimestamp(v.Timestamp), trace.WithAttributes(attrs...))
		end := v.Timestamp.Add(v.Duration)
		span.SetAttributes(attribute.String("utgard.journey.id", v.Journey), attribute.String("utgard.journey.depth", fmt.Sprint(v.Depth)),
			attribute.String("utgard.step", v.Step), attribute.String("utgard.parent", v.Parent), attribute.String("utgard.edge", v.Edge),
			attribute.Bool("utgard.history.incomplete", v.Behavior.Incomplete), attribute.Bool("utgard.history.truncated", v.Behavior.HistoryTruncated))
		span.AddEvent("utgard."+v.Kind, trace.WithTimestamp(end))
		span.End(trace.WithTimestamp(end))

		labels := metric.WithAttributes(attrs...)
		count.Add(ctx, 1, labels)

		if v.Depth > 0 {
			cont.Add(ctx, 1, labels)
		}

		if v.Status >= 400 {
			reject.Add(ctx, 1, labels)
		}

		dur.Record(ctx, v.Duration.Seconds(), labels)
		size.Record(ctx, int64(v.Bytes), labels)
	})
}
