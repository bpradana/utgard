package utgard_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	hp "github.com/bpradana/utgard/internal/legacy"
	"github.com/bpradana/utgard/internal/legacy/alerts"
)

// Keep the same identified visitor and a warm history throughout each sample.
// Admission limits are raised so that a rejection cannot pass as generation.
func benchmarkMessaging(b *testing.B, history int, opts ...hp.Option) *hp.Engine {
	b.Helper()

	budget := hp.DefaultBudget()
	budget.MaxConcurrency = 1024
	budget.Burst, budget.RequestsPerSecond = 1000000, 1000000

	decoy, err := hp.New(append([]hp.Option{
		hp.WithSecret(strings.Repeat("x", 32)), hp.WithWarningHandler(nil),
		hp.WithRoutes("admin"), hp.WithScenarios("messaging"),
		hp.WithResponseProfile("classic"), hp.WithHistoryLimits(hp.HistoryLimits{PerClient: history}),
		hp.WithBudget(budget), hp.WithClientLimit(1000000, 1000000),
	}, opts...)...)
	if err != nil {
		b.Fatal(err)
	}

	return decoy
}

func benchmarkVisit(b *testing.B, decoy *hp.Engine, path string, history int) {
	b.Helper()

	ctx := b.Context()
	req := hp.Request{Method: "GET", Path: path}
	metadata := hp.Metadata{ClientID: "visitor"}

	for range history {
		if resp, ok := decoy.HandleWithMetadata(ctx, req, metadata); !ok || resp.Status != 200 {
			b.Fatal(resp.Status)
		}
	}

	b.ReportAllocs()

	for b.Loop() {
		if resp, ok := decoy.HandleWithMetadata(ctx, req, metadata); !ok || resp.Status != 200 {
			b.Fatal(resp.Status)
		}
	}
}

func BenchmarkObservation(b *testing.B) {
	b.Run("Pass", benchmarkPass)

	for _, history := range []int{1, 64, 256} {
		b.Run(fmt.Sprintf("Identified/history%d", history), func(b *testing.B) {
			benchmarkVisit(b, benchmarkMessaging(b, history), "/api/admin", history)
		})
	}

	b.Run("Follow", benchmarkFollow)

	b.Run("Investigate", benchmarkInvestigate)

	b.Run("Parallel", benchmarkParallel)

	b.Run("Alerts", benchmarkAlerts)
}

type benchmarkSink struct{}

func (benchmarkSink) Destination() string                      { return "local" }
func (benchmarkSink) Send(context.Context, alerts.Alert) error { return nil }

func BenchmarkConcurrentInvestigation(b *testing.B) {
	service := benchmarkMessaging(b, 64)

	ctx := b.Context()
	primeInvestigation(b, service)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			report, err := service.Investigate(ctx, "visitor")
			if err != nil || len(report.Activity) != 64 {
				b.Error("incomplete investigation", err)

				return
			}
		}
	})
}

func benchmarkPass(b *testing.B) {
	service := benchmarkMessaging(b, 64)
	ctx := b.Context()
	r := hp.Request{Method: "GET", Path: "/health"}

	b.ReportAllocs()

	for b.Loop() {
		if _, ok := service.Handle(ctx, r); ok {
			b.Fatal("intercepted")
		}
	}
}

func benchmarkFollow(b *testing.B) {
	service := benchmarkMessaging(b, 64)
	resp, _ := service.HandleWithMetadata(
		b.Context(),
		hp.Request{Method: "GET", Path: "/api/admin"},
		hp.Metadata{ClientID: "visitor"},
	)

	var record hp.Record

	err := json.Unmarshal(resp.Body, &record)
	if err != nil {
		b.Fatal(err)
	}

	benchmarkVisit(b, service, record.Links["messages"], 64)
}

func benchmarkInvestigate(b *testing.B) {
	service := benchmarkMessaging(b, 64)

	ctx := b.Context()
	primeInvestigation(b, service)
	b.ReportAllocs()

	for b.Loop() {
		report, err := service.Investigate(ctx, "visitor")
		if err != nil || len(report.Activity) != 64 {
			b.Fatal(len(report.Activity), err)
		}
	}
}

func benchmarkParallel(b *testing.B) {
	service := benchmarkMessaging(b, 64)
	ctx := b.Context()

	var id atomic.Uint64

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		m := hp.Metadata{ClientID: fmt.Sprintf("client-%d", id.Add(1))}

		r := hp.Request{Method: "GET", Path: "/api/admin"}
		for pb.Next() {
			if resp, ok := service.HandleWithMetadata(ctx, r, m); !ok || resp.Status != 200 {
				b.Error(resp.Status)

				return
			}
		}
	})
}

func benchmarkAlerts(b *testing.B) {
	worker, err := alerts.New(alerts.Config{Notifiers: []alerts.Notifier{benchmarkSink{}}})
	if err != nil {
		b.Fatal(err)
	}

	worker.Start()
	b.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := worker.Close(ctx)
		if err != nil {
			b.Error(err)
		}
	})
	benchmarkVisit(b, benchmarkMessaging(b, 64, hp.WithObserver(worker)), "/api/admin", 64)
}

func primeInvestigation(b *testing.B, service *hp.Engine) {
	b.Helper()

	ctx := b.Context()
	for range 64 {
		resp, ok := service.HandleWithMetadata(
			ctx,
			hp.Request{Method: "GET", Path: "/api/admin"},
			hp.Metadata{ClientID: "visitor"},
		)
		if !ok || resp.Status != 200 {
			b.Fatal(resp.Status)
		}
	}
}
