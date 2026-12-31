// Package otel records Utgard spans, security events and metrics.
package otel

import (
	"context"
	"net/http"
	"strconv"

	hp "github.com/bpradana/utgard"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

// Config accepts application-owned providers.
type Config struct {
	TracerProvider trace.TracerProvider
	MeterProvider  metric.MeterProvider
}

// New records a span covering the generation interval and bounded metric dimensions.
func New(cfg Config) hp.Observer {
	if cfg.TracerProvider == nil {
		cfg.TracerProvider = otel.GetTracerProvider()
	}

	if cfg.MeterProvider == nil {
		cfg.MeterProvider = otel.GetMeterProvider()
	}

	tracer := cfg.TracerProvider.Tracer("utgard")
	meter := cfg.MeterProvider.Meter("utgard")
	instruments := metrics{}
	instruments.configure(meter)

	return hp.ObserverFunc(func(ctx context.Context, event hp.Event) {
		if event.Status == 0 {
			instruments.aux.Add(ctx, 1, metric.WithAttributes(attribute.String("utgard.event", event.Kind)))
			trace.SpanFromContext(ctx).AddEvent("utgard."+event.Kind, trace.WithTimestamp(event.Timestamp))

			return
		}

		attrs := attributes(event)
		_, span := tracer.Start(ctx, "utgard.request", trace.WithTimestamp(event.Timestamp), trace.WithAttributes(attrs...))
		end := event.Timestamp.Add(event.Duration)
		span.SetAttributes(attribute.String("utgard.journey.id", event.Journey),
			attribute.String("utgard.journey.depth", strconv.FormatUint(event.Depth, 10)),
			attribute.String("utgard.step", event.Step),
			attribute.String("utgard.parent", event.Parent),
			attribute.String("utgard.edge", event.Edge),
			attribute.Bool("utgard.history.incomplete", event.Behavior.Incomplete),
			attribute.Bool("utgard.history.truncated", event.Behavior.HistoryTruncated))
		span.AddEvent("utgard."+event.Kind, trace.WithTimestamp(end))
		span.End(trace.WithTimestamp(end))

		labels := metric.WithAttributes(attrs...)
		instruments.count.Add(ctx, 1, labels)

		if event.Depth > 0 {
			instruments.cont.Add(ctx, 1, labels)
		}

		if event.Status >= http.StatusBadRequest {
			instruments.reject.Add(ctx, 1, labels)
		}

		instruments.dur.Record(ctx, event.Duration.Seconds(), labels)
		instruments.size.Record(ctx, int64(event.Bytes), labels)
	})
}

type metrics struct {
	aux    metric.Int64Counter
	count  metric.Int64Counter
	cont   metric.Int64Counter
	reject metric.Int64Counter
	dur    metric.Float64Histogram
	size   metric.Int64Histogram
}

func (instruments *metrics) configure(meter metric.Meter) {
	var err error

	instruments.aux, err = meter.Int64Counter("utgard.auxiliary.events")
	if err != nil {
		otel.Handle(err)

		instruments.aux = noop.Int64Counter{}
	}

	instruments.count, err = meter.Int64Counter("utgard.requests")
	if err != nil {
		otel.Handle(err)

		instruments.count = noop.Int64Counter{}
	}

	instruments.cont, err = meter.Int64Counter("utgard.continuations")
	if err != nil {
		otel.Handle(err)

		instruments.cont = noop.Int64Counter{}
	}

	instruments.reject, err = meter.Int64Counter("utgard.rejections")
	if err != nil {
		otel.Handle(err)

		instruments.reject = noop.Int64Counter{}
	}

	instruments.dur, err = meter.Float64Histogram("utgard.duration", metric.WithUnit("s"))
	if err != nil {
		otel.Handle(err)

		instruments.dur = noop.Float64Histogram{}
	}

	instruments.size, err = meter.Int64Histogram("utgard.response.size", metric.WithUnit("By"))
	if err != nil {
		otel.Handle(err)

		instruments.size = noop.Int64Histogram{}
	}
}

func attributes(event hp.Event) []attribute.KeyValue {
	method := event.Method
	switch method {
	case "GET", "HEAD", "POST", "PUT", "OPTIONS", "PATCH", "DELETE", "CONNECT", "TRACE":
	default:
		method = "_OTHER"
	}

	return []attribute.KeyValue{
		attribute.String("utgard.event", event.Kind),
		attribute.String("utgard.scenario", event.Scenario),
		attribute.String("utgard.resource", event.Resource),
		attribute.String("utgard.budget.reason", event.BudgetReason),
		attribute.String("http.request.method", method),
		attribute.Int("http.response.status_code", event.Status),
	}
}
