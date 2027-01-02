package otel_test

import (
	"maps"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/bpradana/utgard"
	adapter "github.com/bpradana/utgard/integrations/otel"
)

func TestEvents(t *testing.T) {
	t.Parallel()

	reader := metric.NewManualReader()

	observer, err := adapter.New(metric.NewMeterProvider(metric.WithReader(reader)))
	if err != nil {
		t.Fatal(err)
	}

	for _, event := range []utgard.Event{
		{Decoy: 1, Status: 200, Client: "visitor"},
		{Decoy: 1, Status: 200, Signal: utgard.SignalFirstTouch}, // The same request.
		{Decoy: 2, Status: 200, Signal: utgard.SignalDecoyKeyUsed, Critical: true},
		{Signal: utgard.SignalDecoyKeyUsed, Critical: true}, // A real route.
	} {
		observer.Observe(t.Context(), event)
	}

	assertPoints(t, reader, map[string]int64{
		"utgard.requests http.response.status_code=200,utgard.decoy=1": 1,
		"utgard.requests http.response.status_code=200,utgard.decoy=2": 1,
		"utgard.signals utgard.signal=first_touch":                     1,
		"utgard.signals utgard.signal=decoy_key_used":                  2,
	})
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

	reader := metric.NewManualReader()

	err = adapter.RegisterStats(metric.NewMeterProvider(metric.WithReader(reader)), engine)
	if err != nil {
		t.Fatal(err)
	}

	assertPoints(t, reader, map[string]int64{
		"utgard.dropped_events ": 0, "utgard.dropped_critical_events ": 0, "utgard.store.degraded ": 0,
	})
}

func assertPoints(t *testing.T, reader metric.Reader, want map[string]int64) {
	t.Helper()

	var collected metricdata.ResourceMetrics

	err := reader.Collect(t.Context(), &collected)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int64{}

	for _, scope := range collected.ScopeMetrics {
		for _, found := range scope.Metrics {
			for _, point := range points(t, found.Data) {
				got[found.Name+" "+point.Attributes.Encoded(attribute.DefaultEncoder())] = point.Value
			}
		}
	}

	if !maps.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func points(t *testing.T, data metricdata.Aggregation) []metricdata.DataPoint[int64] {
	t.Helper()

	switch typed := data.(type) {
	case metricdata.Sum[int64]:
		return typed.DataPoints
	case metricdata.Gauge[int64]:
		return typed.DataPoints
	default:
		t.Fatalf("unexpected data %T", data)

		return nil
	}
}
