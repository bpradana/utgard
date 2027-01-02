// Package otel counts Utgard events with OpenTelemetry metrics.
package otel

import (
	"context"
	"fmt"

	"github.com/bpradana/utgard"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const scope = "github.com/bpradana/utgard/integrations/otel"

// New returns the observer for utgard.Config. A nil provider uses the global one. Attributes have few values,
// because they never contain data of a visitor.
func New(provider metric.MeterProvider) (utgard.Observer, error) {
	meter := meterOf(provider)

	requests, err := meter.Int64Counter("utgard.requests", metric.WithDescription("Requests that a decoy answered."))
	if err != nil {
		return nil, fmt.Errorf("create request counter: %w", err)
	}

	signals, err := meter.Int64Counter("utgard.signals", metric.WithDescription("Detections by signal."))
	if err != nil {
		return nil, fmt.Errorf("create signal counter: %w", err)
	}

	return utgard.ObserverFunc(func(ctx context.Context, event utgard.Event) {
		if event.Signal != "" {
			signals.Add(ctx, 1, metric.WithAttributes(attribute.String("utgard.signal", string(event.Signal))))
		}

		if event.Decoy != 0 && (event.Signal == "" || event.Signal == utgard.SignalDecoyKeyUsed) {
			requests.Add(ctx, 1, metric.WithAttributes(
				attribute.Int("utgard.decoy", int(event.Decoy)),
				attribute.Int("http.response.status_code", event.Status),
			))
		}
	}), nil
}

// RegisterStats exports the dropped events and the state of the shared store of engine. A nil provider uses the
// global one.
func RegisterStats(provider metric.MeterProvider, engine *utgard.Engine) error {
	meter := meterOf(provider)

	err := countDropped(meter, "utgard.dropped_events", "Events that never reached the observer.",
		func() uint64 { return engine.Stats().DroppedEvents })
	if err != nil {
		return err
	}

	err = countDropped(meter, "utgard.dropped_critical_events", "Critical events that never reached the observer.",
		func() uint64 { return engine.Stats().DroppedCritical })
	if err != nil {
		return err
	}

	_, err = meter.Int64ObservableGauge("utgard.store.degraded",
		metric.WithDescription("1 while the shared store fails and tracking is local."),
		metric.WithInt64Callback(func(_ context.Context, result metric.Int64Observer) error {
			if engine.Stats().Degraded {
				result.Observe(1)
			} else {
				result.Observe(0)
			}

			return nil
		}))
	if err != nil {
		return fmt.Errorf("create store gauge: %w", err)
	}

	return nil
}

func countDropped(meter metric.Meter, name, description string, count func() uint64) error {
	_, err := meter.Int64ObservableCounter(name, metric.WithDescription(description),
		metric.WithInt64Callback(func(_ context.Context, result metric.Int64Observer) error {
			result.Observe(int64(count())) //nolint:gosec // A count of events fits.

			return nil
		}))
	if err != nil {
		return fmt.Errorf("create counter %s: %w", name, err)
	}

	return nil
}

func meterOf(provider metric.MeterProvider) metric.Meter {
	if provider == nil {
		provider = otel.GetMeterProvider()
	}

	return provider.Meter(scope)
}
