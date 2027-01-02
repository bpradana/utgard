package prometheus_test

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bpradana/utgard"
	metrics "github.com/bpradana/utgard/integrations/prometheus"
)

func TestEvents(t *testing.T) {
	t.Parallel()

	registry := prometheus.NewRegistry()

	observer, err := metrics.New(registry)
	if err != nil {
		t.Fatal(err)
	}

	for _, event := range []utgard.Event{
		{Decoy: 1, Status: 200, Client: "visitor"},
		{Decoy: 1, Status: 200, Signal: utgard.SignalFirstTouch}, // The same request.
		{Decoy: 2, Status: 401},
		{Decoy: 2, Status: 200, Signal: utgard.SignalDecoyKeyUsed, Critical: true},
		{Signal: utgard.SignalDecoyKeyUsed, Critical: true}, // A real route.
	} {
		observer.Observe(t.Context(), event)
	}

	err = testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP utgard_requests_total Requests that a decoy answered.
# TYPE utgard_requests_total counter
utgard_requests_total{decoy="1",status="200"} 1
utgard_requests_total{decoy="2",status="200"} 1
utgard_requests_total{decoy="2",status="401"} 1
# HELP utgard_signals_total Detections by signal.
# TYPE utgard_signals_total counter
utgard_signals_total{signal="decoy_key_used"} 2
utgard_signals_total{signal="first_touch"} 1
`))
	if err != nil {
		t.Error(err)
	}
}

func TestStats(t *testing.T) {
	t.Parallel()

	engine, err := utgard.New(utgard.Config{
		Secret: []byte(strings.Repeat("metrics!", 4)),
		Decoys: []utgard.Decoy{{Path: "/api/admin/settings", Kind: "settings", ID: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}

	registry := prometheus.NewRegistry()

	err = metrics.RegisterStats(registry, engine)
	if err != nil {
		t.Fatal(err)
	}

	err = testutil.GatherAndCompare(registry, strings.NewReader(`
# HELP utgard_dropped_critical_events_total Critical events that never reached the observer.
# TYPE utgard_dropped_critical_events_total counter
utgard_dropped_critical_events_total 0
# HELP utgard_dropped_events_total Events that never reached the observer.
# TYPE utgard_dropped_events_total counter
utgard_dropped_events_total 0
# HELP utgard_store_degraded 1 while the shared store fails and tracking is local.
# TYPE utgard_store_degraded gauge
utgard_store_degraded 0
`))
	if err != nil {
		t.Error(err)
	}
}

func TestFailedRegistrationLeavesNothing(t *testing.T) {
	t.Parallel()

	registry := prometheus.NewRegistry()
	taken := prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "utgard_signals_total", Help: "Detections by signal."}, []string{"signal"})
	registry.MustRegister(taken)

	_, err := metrics.New(registry)
	if err == nil {
		t.Fatal("a name was registered twice")
	}

	registry.Unregister(taken)

	_, err = metrics.New(registry)
	if err != nil {
		t.Errorf("the failed call left a metric: %v", err)
	}
}
