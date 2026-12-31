// Package prometheus exposes Utgard events through a Prometheus registry.
package prometheus

import (
	"context"

	hp "github.com/bpradana/utgard"
	p "github.com/prometheus/client_golang/prometheus"
)

// New registers the metrics and returns the observer to pass to WithObserver.
func New(reg p.Registerer) (hp.Observer, error) {
	counter := func(name string) p.Counter { return p.NewCounter(p.CounterOpts{Name: "utgard_" + name, Help: name}) }
	hist := func(name string, b []float64) p.Histogram {
		return p.NewHistogram(p.HistogramOpts{Name: "utgard_" + name, Help: name, Buckets: b})
	}
	signals := p.NewCounterVec(p.CounterOpts{Name: "utgard_signals_total", Help: "Crossed behavioral thresholds."}, []string{"signal"})
	limits := p.NewCounterVec(p.CounterOpts{Name: "utgard_limits_total", Help: "Budget rejections by reason."}, []string{"reason"})
	events := p.NewCounterVec(p.CounterOpts{Name: "utgard_auxiliary_events_total", Help: "Operational and credential events without an HTTP response."}, []string{"kind"})
	requests := p.NewCounterVec(p.CounterOpts{Name: "utgard_requests_total", Help: "Decoy requests by outcome."}, []string{"outcome"})
	cont, reject := counter("continuations_total"), counter("rejections_total")
	depth, duration, size := hist("journey_depth", p.ExponentialBuckets(1, 2, 14)), hist("generation_duration_seconds", p.ExponentialBuckets(.000001, 4, 11)), hist("response_bytes", p.ExponentialBuckets(64, 2, 10))
	active := p.NewGauge(p.GaugeOpts{Name: "utgard_inflight_requests", Help: "Active generators sampled at response completion."})

	var registered []p.Collector

	for _, c := range []p.Collector{signals, limits, events, requests, cont, reject, depth, duration, size, active} {
		if err := reg.Register(c); err != nil {
			for _, prev := range registered {
				reg.Unregister(prev)
			}

			return nil, err
		}

		registered = append(registered, c)
	}

	return hp.ObserverFunc(func(_ context.Context, v hp.Event) {
		for _, sig := range v.Signals {
			signals.WithLabelValues(string(sig)).Inc()
		}

		if v.Status == 0 {
			events.WithLabelValues(v.Kind).Inc()
			return
		}

		if v.BudgetReason != "" {
			limits.WithLabelValues(v.BudgetReason).Inc()
		}

		requests.WithLabelValues(v.Kind).Inc()

		if v.Depth > 0 {
			cont.Inc()
		}

		if v.Status >= 400 {
			reject.Inc()
		}

		depth.Observe(float64(v.Depth))
		duration.Observe(v.Duration.Seconds())
		size.Observe(float64(v.Bytes))
		active.Set(float64(v.Inflight))
	}), nil
}
