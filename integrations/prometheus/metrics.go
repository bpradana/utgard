// Package prometheus exposes Utgard events through a Prometheus registry.
package prometheus

import (
	"context"
	"fmt"
	"net/http"

	hp "github.com/bpradana/utgard"
	p "github.com/prometheus/client_golang/prometheus"
)

// New registers the metrics and returns the observer to pass to WithObserver.
func New(reg p.Registerer) (hp.Observer, error) {
	counter := func(name string) p.Counter {
		return p.NewCounter(p.CounterOpts{
			Name: "utgard_" + name,
			Help: name,
		})
	}
	hist := func(name string, b []float64) p.Histogram {
		return p.NewHistogram(p.HistogramOpts{
			Name:    "utgard_" + name,
			Help:    name,
			Buckets: b,
		})
	}
	signals := p.NewCounterVec(p.CounterOpts{
		Name: "utgard_signals_total",
		Help: "Crossed behavioral thresholds.",
	}, []string{"signal"})
	limits := p.NewCounterVec(p.CounterOpts{
		Name: "utgard_limits_total",
		Help: "Budget rejections by reason.",
	}, []string{"reason"})
	events := p.NewCounterVec(p.CounterOpts{
		Name: "utgard_auxiliary_events_total",
		Help: "Operational and credential events without an HTTP response.",
	}, []string{"kind"})
	requests := p.NewCounterVec(p.CounterOpts{
		Name: "utgard_requests_total",
		Help: "Decoy requests by outcome.",
	}, []string{"outcome"})
	cont, reject := counter("continuations_total"), counter("rejections_total")
	depth, duration, size := hist("journey_depth", p.ExponentialBuckets(1, 2, 14)),
		hist("generation_duration_seconds", p.ExponentialBuckets(.000001, 4, 11)),
		hist("response_bytes", p.ExponentialBuckets(64, 2, 10))
	active := p.NewGauge(p.GaugeOpts{
		Name: "utgard_inflight_requests",
		Help: "Active generators sampled at response completion.",
	})

	request := requestMetrics{limits, requests, cont, reject, depth, duration, size, active}

	err := registerMetrics(reg, signals, limits, events, requests, cont, reject, depth, duration, size, active)
	if err != nil {
		return nil, err
	}

	return hp.ObserverFunc(func(_ context.Context, event hp.Event) {
		for _, sig := range event.Signals {
			signals.WithLabelValues(string(sig)).Inc()
		}

		if event.Status == 0 {
			events.WithLabelValues(event.Kind).Inc()

			return
		}

		request.observe(event)
	}), nil
}

func registerMetrics(reg p.Registerer, collectors ...p.Collector) error {
	var registered []p.Collector

	for _, collector := range collectors {
		err := reg.Register(collector)
		if err != nil {
			for _, prev := range registered {
				reg.Unregister(prev)
			}

			return fmt.Errorf("register metric: %w", err)
		}

		registered = append(registered, collector)
	}

	return nil
}

type requestMetrics struct {
	limits   *p.CounterVec
	requests *p.CounterVec
	cont     p.Counter
	reject   p.Counter
	depth    p.Histogram
	duration p.Histogram
	size     p.Histogram
	active   p.Gauge
}

func (metrics requestMetrics) observe(event hp.Event) {
	if event.BudgetReason != "" {
		metrics.limits.WithLabelValues(event.BudgetReason).Inc()
	}

	metrics.requests.WithLabelValues(event.Kind).Inc()

	if event.Depth > 0 {
		metrics.cont.Inc()
	}

	if event.Status >= http.StatusBadRequest {
		metrics.reject.Inc()
	}

	metrics.depth.Observe(float64(event.Depth))
	metrics.duration.Observe(event.Duration.Seconds())
	metrics.size.Observe(float64(event.Bytes))
	metrics.active.Set(float64(event.Inflight))
}
