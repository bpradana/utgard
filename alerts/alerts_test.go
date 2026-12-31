package alerts

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	hp "github.com/bpradana/utgard"
)

type fake struct {
	calls atomic.Int64
}

func (f *fake) Destination() string { return "test" }

func (f *fake) Send(context.Context, Alert) error { f.calls.Add(1); return errors.New("unavailable") }

func TestPolicies(t *testing.T) {
	now := time.Unix(18000, 0)
	store := NewMemoryStore().(*memory)
	store.now = func() time.Time { return now }
	cfg := Config{Store: store, Notifiers: []Notifier{&fake{}}}

	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	b, _ := New(cfg)
	ctx := t.Context()

	for _, d := range []uint64{0, 1, 9, 10, 47} {
		for _, e := range []*Engine{a, b} {
			e.evaluate(ctx, hp.Event{Journey: "j", Depth: d, Status: 200}, now)
		}
	}

	if len(a.queue) != 1 || len(b.queue) != 0 || (<-a.queue).Event.Depth != 10 {
		t.Fatal("depth or deduplication")
	}

	now = now.Add(30 * time.Minute)
	b.evaluate(ctx, hp.Event{Journey: "j", Depth: 11, Status: 200}, now)

	if len(b.queue) != 1 {
		t.Fatal("cooldown")
	}

	for _, n := range []int{60, 59, 60, 60, 60} {
		for range n {
			a.Observe(ctx, hp.Event{Kind: "discovery"})
		}

		a.persist(ctx, now.Add(time.Second))
		now = now.Add(time.Minute)
		a.flush(ctx, now.Add(2*time.Second))
	}

	if len(a.queue) != 1 || (<-a.queue).Count != 180 {
		t.Fatal("traffic windows")
	}

	for range 2000 {
		a.Observe(ctx, hp.Event{Kind: "rate_limited", BudgetReason: "rate"})
	}

	a.persist(ctx, now.Add(time.Second))
	now = now.Add(5 * time.Minute)
	a.flush(ctx, now.Add(2*time.Second))

	if len(a.queue) != 1 || (<-a.queue).Count != 2000 {
		t.Fatal("budget aggregation")
	}

	for range 10 {
		a.evaluate(ctx, hp.Event{Kind: "render_failed", Status: 503}, now)
	}

	if len(a.queue) != 1 {
		t.Fatal("failure suppression")
	}
}

type offline struct{}

func (offline) Add(context.Context, string, int64, time.Duration) (int64, error) {
	return 0, errors.New("offline")
}

func TestDrain(t *testing.T) {
	sink := &fake{}

	var drops atomic.Int64

	e, err := New(Config{Notifiers: []Notifier{sink}, QueueSize: 1, Store: offline{}, Metric: func(k string, _ time.Duration) {
		if k == "event_drop" {
			drops.Add(1)
		}
	}})
	if err != nil {
		t.Fatal(err)
	}

	for range 4 {
		e.Observe(t.Context(), hp.Event{Kind: "render_failed"})
	}

	e.Start()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	if e.Close(ctx) != nil || sink.calls.Load() != 1 || drops.Load() != 3 {
		t.Fatal("queue pressure or shutdown")
	}
}

func TestFirstTouch(t *testing.T) {
	p := DefaultPolicy()
	p.Depth = 1

	a, err := New(Config{Policy: p, Notifiers: []Notifier{&fake{}}})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	a.cfg.Store.(*memory).now = func() time.Time { return now }
	for _, id := range []string{"one", "one", "two"} {
		a.Observe(t.Context(), hp.Event{Kind: "discovery", ClientID: id, Status: 200})
		a.evaluate(t.Context(), <-a.events, now)
	}

	if len(a.queue) != 2 {
		t.Fatal(len(a.queue))
	}

	now = now.Add(p.DiscoveryCooldown)
	a.evaluate(t.Context(), hp.Event{Kind: "discovery", ClientID: "one", Status: 200}, now)

	if len(a.queue) != 3 {
		t.Fatal("cooldown")
	}
}

func TestBehaviorCooldown(t *testing.T) {
	a, err := New(Config{Notifiers: []Notifier{&fake{}}})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"one", "one", "two"} {
		a.Observe(t.Context(), hp.Event{Kind: "rate_limited", BudgetReason: "client_concurrency", ClientID: id, Signals: []hp.Signal{"budget_pressure"}})

		select {
		case ev := <-a.events:
			a.evaluate(t.Context(), ev, time.Now())
		default:
			t.Fatal("dropped budget signal")
		}
	}

	if len(a.queue) != 2 || a.clientConcurrent.Load() != 3 {
		t.Fatal("wrong deduplication or budget")
	}
}
