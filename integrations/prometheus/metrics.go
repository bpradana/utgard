// Package prometheus counts Utgard events.
package prometheus

import (
	"context"
	"fmt"
	"strconv"

	"github.com/bpradana/utgard"
	"github.com/prometheus/client_golang/prometheus"
)

// New registers the counters and returns the observer for utgard.Config. Labels have few values, because they never
// contain data of a visitor.
func New(registry prometheus.Registerer) (utgard.Observer, error) {
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "utgard_requests_total",
		Help: "Requests that a decoy answered.",
	}, []string{"decoy", "status"})
	signals := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "utgard_signals_total",
		Help: "Detections by signal.",
	}, []string{"signal"})

	err := register(registry, requests, signals)
	if err != nil {
		return nil, err
	}

	return utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
		if event.Signal != "" {
			signals.WithLabelValues(string(event.Signal)).Inc()
		}

		if event.Decoy != 0 && (event.Signal == "" || event.Signal == utgard.SignalDecoyKeyUsed) {
			requests.WithLabelValues(strconv.Itoa(int(event.Decoy)), strconv.Itoa(event.Status)).Inc()
		}
	}), nil
}

// RegisterStats exports the dropped events and the state of the shared store of engine.
func RegisterStats(registry prometheus.Registerer, engine *utgard.Engine) error {
	return register(registry,
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "utgard_dropped_events_total",
			Help: "Events that never reached the observer.",
		}, func() float64 { return float64(engine.Stats().DroppedEvents) }),
		prometheus.NewCounterFunc(prometheus.CounterOpts{
			Name: "utgard_dropped_critical_events_total",
			Help: "Critical events that never reached the observer.",
		}, func() float64 { return float64(engine.Stats().DroppedCritical) }),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "utgard_store_degraded",
			Help: "1 while the shared store fails and tracking is local.",
		}, func() float64 {
			if engine.Stats().Degraded {
				return 1
			}

			return 0
		}),
	)
}

// register adds all collectors or none.
func register(registry prometheus.Registerer, collectors ...prometheus.Collector) error {
	for i, collector := range collectors {
		err := registry.Register(collector)
		if err != nil {
			for _, earlier := range collectors[:i] {
				registry.Unregister(earlier)
			}

			return fmt.Errorf("register metrics: %w", err)
		}
	}

	return nil
}
