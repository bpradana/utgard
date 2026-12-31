package prometheus_test

import (
	"testing"

	subject "github.com/bpradana/utgard/integrations/prometheus"

	hp "github.com/bpradana/utgard"
	p "github.com/prometheus/client_golang/prometheus"
)

func TestAuxiliaryEvent(t *testing.T) {
	t.Parallel()

	reg := p.NewRegistry()

	obs, err := subject.New(reg)
	if err != nil {
		t.Fatal(err)
	}

	obs.Observe(t.Context(), hp.Event{Kind: "history_failed"})
	obs.Observe(t.Context(), hp.Event{Status: 200, Kind: "discovery"})

	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}

	counts := map[string]float64{}

	for _, f := range families {
		for _, m := range f.GetMetric() {
			counts[f.GetName()] += m.GetCounter().GetValue() + float64(m.GetHistogram().GetSampleCount())
		}
	}

	for _, name := range []string{"utgard_requests_total", "utgard_auxiliary_events_total", "utgard_response_bytes"} {
		if counts[name] != 1 {
			t.Fatal(name, counts)
		}
	}
}
