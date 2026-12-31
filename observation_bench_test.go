package utgard_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/alerts"
)

// Keep the same identified visitor and a warm history throughout each sample.
// Admission limits are raised so that a rejection cannot pass as generation.
func benchmarkMessaging(b *testing.B, history int, opts ...hp.Option) *hp.Engine {
	b.Helper()

	budget := hp.DefaultBudget()
	budget.MaxConcurrency = 1024
	budget.Burst, budget.RequestsPerSecond = 1000000, 1000000

	e, err := hp.New(append([]hp.Option{
		hp.WithSecret(strings.Repeat("x", 32)), hp.WithWarningHandler(nil),
		hp.WithRoutes("admin"), hp.WithScenarios("messaging"),
		hp.WithResponseProfile("classic"), hp.WithHistoryLimits(hp.HistoryLimits{PerClient: history}),
		hp.WithBudget(budget), hp.WithClientLimit(1000000, 1000000),
	}, opts...)...)
	if err != nil {
		b.Fatal(err)
	}

	return e
}

func benchmarkVisit(b *testing.B, e *hp.Engine, path string, history int) {
	b.Helper()

	ctx := b.Context()
	r := hp.Request{Method: "GET", Path: path}
	m := hp.Metadata{ClientID: "visitor"}

	for range history {
		if resp, ok := e.HandleWithMetadata(ctx, r, m); !ok || resp.Status != 200 {
			b.Fatal(resp.Status)
		}
	}

	b.ReportAllocs()

	for b.Loop() {
		if resp, ok := e.HandleWithMetadata(ctx, r, m); !ok || resp.Status != 200 {
			b.Fatal(resp.Status)
		}
	}
}

func BenchmarkObservation(b *testing.B) {
	b.Run("Pass", func(b *testing.B) {
		e := benchmarkMessaging(b, 64)
		ctx := b.Context()
		r := hp.Request{Method: "GET", Path: "/health"}

		b.ReportAllocs()

		for b.Loop() {
			if _, ok := e.Handle(ctx, r); ok {
				b.Fatal("intercepted")
			}
		}
	})

	for _, history := range []int{1, 64, 256} {
		b.Run(fmt.Sprintf("Identified/history%d", history), func(b *testing.B) {
			benchmarkVisit(b, benchmarkMessaging(b, history), "/api/admin", history)
		})
	}

	b.Run("Follow", func(b *testing.B) {
		e := benchmarkMessaging(b, 64)
		resp, _ := e.HandleWithMetadata(b.Context(), hp.Request{Method: "GET", Path: "/api/admin"}, hp.Metadata{ClientID: "visitor"})

		var r hp.Record
		if err := json.Unmarshal(resp.Body, &r); err != nil {
			b.Fatal(err)
		}

		benchmarkVisit(b, e, r.Links["messages"], 64)
	})

	b.Run("Investigate", func(b *testing.B) {
		e := benchmarkMessaging(b, 64)

		ctx := b.Context()
		for range 64 {
			if resp, ok := e.HandleWithMetadata(ctx, hp.Request{Method: "GET", Path: "/api/admin"}, hp.Metadata{ClientID: "visitor"}); !ok || resp.Status != 200 {
				b.Fatal(resp.Status)
			}
		}

		b.ReportAllocs()

		for b.Loop() {
			if report, err := e.Investigate(ctx, "visitor"); err != nil || len(report.Activity) != 64 {
				b.Fatal(len(report.Activity), err)
			}
		}
	})

	b.Run("Parallel", func(b *testing.B) {
		e := benchmarkMessaging(b, 64)
		ctx := b.Context()

		var id atomic.Uint64

		b.ReportAllocs()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			m := hp.Metadata{ClientID: fmt.Sprintf("client-%d", id.Add(1))}

			r := hp.Request{Method: "GET", Path: "/api/admin"}
			for pb.Next() {
				if resp, ok := e.HandleWithMetadata(ctx, r, m); !ok || resp.Status != 200 {
					b.Error(resp.Status)
					return
				}
			}
		})
	})

	b.Run("Alerts", func(b *testing.B) {
		worker, err := alerts.New(alerts.Config{Notifiers: []alerts.Notifier{benchmarkSink{}}})
		if err != nil {
			b.Fatal(err)
		}

		worker.Start()
		b.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			if err := worker.Close(ctx); err != nil {
				b.Error(err)
			}
		})
		benchmarkVisit(b, benchmarkMessaging(b, 64, hp.WithObserver(worker)), "/api/admin", 64)
	})
}

type benchmarkSink struct{}

func (benchmarkSink) Destination() string                      { return "local" }
func (benchmarkSink) Send(context.Context, alerts.Alert) error { return nil }

func BenchmarkConcurrentInvestigation(b *testing.B) {
	e := benchmarkMessaging(b, 64)

	ctx := b.Context()
	for range 64 {
		resp, ok := e.HandleWithMetadata(ctx, hp.Request{Method: "GET", Path: "/api/admin"}, hp.Metadata{ClientID: "visitor"})
		if !ok || resp.Status != 200 {
			b.Fatal(resp.Status)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			report, err := e.Investigate(ctx, "visitor")
			if err != nil || len(report.Activity) != 64 {
				b.Error("incomplete investigation", err)
				return
			}
		}
	})
}
