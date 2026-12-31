package alerts

import (
	"context"
	"errors"
	"strconv"
	"sync"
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

func (e *Engine) evaluate(ctx context.Context, v hp.Event, now time.Time) {
	e.Observe(ctx, v)

	for _, q := range []chan pending{e.criticalEvents, e.events} {
		for len(q) > 0 {
			item := <-q
			e.emit(ctx, item.alert, item.key, item.ttl, now)
		}
	}
}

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
			a.Observe(ctx, hp.Event{Kind: "exploration", Timestamp: now, Status: 200})
		}

		a.persist(ctx)

		now = now.Add(time.Minute)
		a.flush(ctx, now.Add(2*time.Second))
	}

	if len(a.queue) != 1 || (<-a.queue).Count != 180 {
		t.Fatal("traffic windows")
	}

	for range 2000 {
		a.Observe(ctx, hp.Event{Kind: "rate_limited", BudgetReason: "rate", Timestamp: now, Status: 429})
	}

	a.persist(ctx)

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
		v := <-a.events
		a.emit(t.Context(), v.alert, v.key, v.ttl, now)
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
		a.Observe(t.Context(), hp.Event{Kind: "rate_limited", Status: 429, Timestamp: time.Unix(6000, 0), BudgetReason: "client_concurrency", ClientID: id, Signals: []hp.Signal{"budget_pressure"}})

		select {
		case ev := <-a.events:
			a.emit(t.Context(), ev.alert, ev.key, ev.ttl, time.Now())
		default:
			t.Fatal("dropped budget signal")
		}
	}

	if len(a.queue) != 2 || a.counts[bucket{"client_concurrency", 20}] != 3 {
		t.Fatal("wrong deduplication or budget")
	}
}

func TestFilters(t *testing.T) {
	cfg := Config{Notifiers: []Notifier{&fake{}}, MinSeverity: High, AllowedSignals: []hp.Signal{"first_touch", "invalid_references", "budget_pressure"}, DisabledSignals: []hp.Signal{"budget_pressure"}, SeverityOverrides: map[hp.Signal]Severity{"first_touch": Critical}}

	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	cfg.AllowedSignals[0] = "deep_exploration"
	cfg.DisabledSignals[0] = "first_touch"
	cfg.SeverityOverrides["first_touch"] = Info

	e.evaluate(t.Context(), hp.Event{Kind: "discovery", Status: 200, Signals: []hp.Signal{"first_touch", "systematic_enumeration", "invalid_references", "budget_pressure"}}, time.Now())

	if len(e.criticalQueue) != 1 || len(e.queue) != 0 || (<-e.criticalQueue).Signal != "first_touch" {
		t.Fatal("filters")
	}

	for _, bad := range []Config{{AllowedSignals: []hp.Signal{"unknown"}}, {MinSeverity: -1}, {SeverityOverrides: map[hp.Signal]Severity{"first_touch": 42}}, {CriticalQueueSize: -1}} {
		bad.Notifiers = cfg.Notifiers
		if _, err := New(bad); err == nil {
			t.Fatal("accepted invalid settings")
		}
	}
}

func TestReservedCapacity(t *testing.T) {
	sink := &fake{}
	p := DefaultPolicy()
	p.MaxPerMinute = 1
	p.CriticalMaxPerMinute = 1
	cfg := Config{Notifiers: []Notifier{sink}, Store: NewMemoryStore(), Policy: p, QueueSize: 1, CriticalQueueSize: 1}

	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"a", "b"} {
		e.Observe(t.Context(), hp.Event{Kind: "discovery", Status: 200, ClientID: id})
	}

	e.Observe(t.Context(), hp.Event{Kind: "honeytoken_used", Journey: "j"})

	if len(e.criticalEvents) != 1 || len(e.events) != 1 {
		t.Fatal("capacity")
	}

	if err := e.Close(t.Context()); err != nil || sink.calls.Load() != 2 {
		t.Fatal(err, sink.calls.Load())
	}
}

func TestIndependentQuotas(t *testing.T) {
	now := time.Unix(18000, 0)
	sink := &fake{}
	p := DefaultPolicy()
	p.MaxPerMinute = 1
	p.CriticalMaxPerMinute = 1
	cfg := Config{Notifiers: []Notifier{sink}, Policy: p, Store: NewMemoryStore()}
	a, _ := New(cfg)

	b, _ := New(cfg)
	for _, e := range []*Engine{a, b} {
		e.send(t.Context(), Alert{Severity: High}, now)
	}

	if sink.calls.Load() != 1 {
		t.Fatal("ordinary quota")
	}

	for _, e := range []*Engine{b, a} {
		e.send(t.Context(), Alert{Severity: Critical}, now)
	}

	if sink.calls.Load() != 2 {
		t.Fatal("critical quota")
	}
}

func TestFullStandardQueueAndTokenFallback(t *testing.T) {
	e, err := New(Config{Notifiers: []Notifier{&fake{}}, QueueSize: 1, DisabledSignals: []hp.Signal{"cross_client_credential"}})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"one", "two"} {
		e.evaluate(t.Context(), hp.Event{Kind: "discovery", Status: 200, ClientID: id}, time.Now())
	}

	e.evaluate(t.Context(), hp.Event{Kind: "honeytoken_used", CrossClient: true, Signals: []hp.Signal{"cross_client_credential", "honeytoken_used"}}, time.Now())

	if len(e.queue) != 1 || len(e.criticalQueue) != 1 || (<-e.criticalQueue).Signal != "honeytoken_used" {
		t.Fatal("lost fallback or shared capacity")
	}
}

func TestConcurrentObservation(t *testing.T) {
	sink := &fake{}

	e, err := New(Config{Notifiers: []Notifier{sink}})
	if err != nil {
		t.Fatal(err)
	}

	e.Start()

	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			e.Observe(t.Context(), hp.Event{Kind: "discovery", Status: 200, ClientID: "client"})
			e.Observe(t.Context(), hp.Event{Kind: "honeytoken_used", ClientID: "client", Journey: "one"})
		})
	}

	wg.Wait()

	if err := e.Close(t.Context()); err != nil || sink.calls.Load() != 2 {
		t.Fatal(err, sink.calls.Load())
	}
}

func TestRejectedEntry(t *testing.T) {
	sink := &fake{}

	e, err := New(Config{Notifiers: []Notifier{sink}})
	if err != nil {
		t.Fatal(err)
	}

	for _, method := range []string{"POST", "PUT", "OPTIONS"} {
		e.Observe(t.Context(), hp.Event{Kind: "method_not_allowed", Route: "admin", Method: method, Status: 405, ClientID: "one"})
	}

	if err := e.Close(t.Context()); err != nil || sink.calls.Load() != 1 {
		t.Fatal(sink.calls.Load(), err)
	}
}

func TestFirstExploration(t *testing.T) {
	now := time.Now()
	store := NewMemoryStore().(*memory)
	store.now = func() time.Time { return now }
	cfg := Config{Store: store, Notifiers: []Notifier{&fake{}}}

	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	b, _ := New(cfg)
	v := hp.Event{Kind: "exploration", Journey: "journey", ClientRef: "A", Depth: 10, Method: "HEAD", Status: 200, JourneyExpires: now.Add(2 * time.Hour)}
	a.evaluate(t.Context(), v, now)
	v.Method = "GET"
	v.Depth = 1
	v.Status = 404
	a.evaluate(t.Context(), v, now)

	if len(a.queue) != 0 {
		t.Fatal("unsuccessful follow")
	}

	v.Status = 200
	a.evaluate(t.Context(), v, now)

	if len(a.queue) != 1 {
		t.Fatal("missing first follow")
	}

	first := <-a.queue
	if first.Signal != "first_exploration" || first.Severity != Warning || first.Kind != "exploration" {
		t.Fatal(first)
	}

	now = now.Add(time.Hour)
	b.evaluate(t.Context(), v, now)

	if len(b.queue) != 0 {
		t.Fatal("repeated follow")
	}

	v.Depth = 10
	v.Kind = "deep_exploration"
	b.evaluate(t.Context(), v, now)

	if len(b.queue) != 1 || (<-b.queue).Signal != "deep_exploration" {
		t.Fatal("missing milestone")
	}

	v.ClientRef = "B"
	b.evaluate(t.Context(), v, now)

	if len(b.queue) != 1 || (<-b.queue).Signal != "first_exploration" {
		t.Fatal("shared link")
	}
}

type broken struct{}

func (broken) Destination() string                                              { panic("broken") }
func (broken) Send(context.Context, Alert) error                                { panic("broken") }
func (broken) Add(context.Context, string, int64, time.Duration) (int64, error) { panic("broken") }

func TestBadCallbacks(t *testing.T) {
	for _, n := range []Notifier{nil, (*fake)(nil), broken{}} {
		if _, err := New(Config{Notifiers: []Notifier{n}}); err == nil {
			t.Fatal("bad notifier")
		}
	}

	sink := new(fake)

	e, err := New(Config{Notifiers: []Notifier{sink}, Store: broken{}, Metric: func(string, time.Duration) { panic("broken") }})
	if err != nil {
		t.Fatal(err)
	}

	e.Observe(t.Context(), hp.Event{Kind: "discovery", Status: 200})

	if err = e.Close(t.Context()); err != nil || sink.calls.Load() != 1 {
		t.Fatal(err, sink.calls.Load())
	}
}

func TestBoundaryAggregation(t *testing.T) {
	p := DefaultPolicy()
	p.BudgetWindow = time.Minute
	now := time.Unix(18000, 0)

	e, err := New(Config{Notifiers: []Notifier{new(fake)}, Policy: p})
	if err != nil {
		t.Fatal(err)
	}

	e.lastBudget = now.Unix()/60 - 1
	for _, offset := range []int{-1, 0, 1} {
		e.Observe(t.Context(), hp.Event{Kind: "rate_limited", Timestamp: now.Add(time.Duration(offset) * time.Millisecond), Status: 429})
	}

	e.persist(t.Context())
	e.flush(t.Context(), now.Add(61*time.Second))

	if len(e.queue) != 2 || (<-e.queue).Count != 1 || (<-e.queue).Count != 2 {
		t.Fatal("miscounted boundary")
	}
}

func TestFixedExpiry(t *testing.T) {
	now := time.Unix(20000, 0)
	m := NewMemoryStore().(*memory)
	m.now = func() time.Time { return now }

	for _, key := range []string{"old", "young", "other"} {
		ttl := time.Minute
		if key == "young" {
			ttl = time.Second
		}

		if _, err := m.Add(t.Context(), key, 1, ttl); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := m.Add(t.Context(), "young", 1, time.Hour); err != nil {
		t.Fatal(err)
	}

	now = now.Add(time.Second)
	if n, err := m.Add(t.Context(), "young", 0, 0); err != nil || n != 0 || len(m.entries) != 2 {
		t.Fatal(n, err, len(m.entries))
	}
}

func TestFollowCapacityIsolation(t *testing.T) {
	e, err := New(Config{Notifiers: []Notifier{new(fake)}})
	if err != nil {
		t.Fatal(err)
	}

	e.evaluate(t.Context(), hp.Event{Kind: "exploration", Journey: "one", ClientRef: "a", Depth: 1, Method: "GET", Status: 200}, time.Now())

	m := e.cfg.Store.(*memory)
	if len(m.follows.entries) != 1 || len(m.entries) != 0 {
		t.Fatal("follow consumes critical alert capacity")
	}
}

func TestFullFollowPoolPreservesCounterState(t *testing.T) {
	e, err := New(Config{Notifiers: []Notifier{new(fake)}})
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	key := e.prefix + "sent:critical"
	e.add(ctx, key, 1, time.Minute)

	m := e.cfg.Store.(*memory)
	for i := range 65536 {
		m.follows.entries[strconv.Itoa(i)] = counter{}
	}

	if n := e.add(ctx, e.prefix+"sent:follow:overflow", 1, time.Minute); n != 1 {
		t.Fatal("missing first follow during overflow")
	}

	if len(e.local.(*memory).follows.entries) != 1 {
		t.Fatal("missing fallback counter")
	}

	if n := e.add(ctx, key, 1, time.Minute); n != 2 {
		t.Fatal("critical cooldown lost during follow overflow")
	}
}
