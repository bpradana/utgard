package alerts

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	hp "github.com/bpradana/utgard/internal/legacy"
)

type fake struct {
	calls atomic.Int64
}

func (f *fake) Destination() string { return "test" }

func (f *fake) Send(context.Context, Alert) error {
	f.calls.Add(1)

	return alertError("unavailable")
}

func (e *Engine) evaluate(ctx context.Context, event hp.Event, now time.Time) {
	e.Observe(ctx, event)

	for _, queue := range []chan pending{e.criticalEvents, e.events} {
		for len(queue) > 0 {
			item := <-queue
			e.emit(ctx, item.alert, item.key, item.ttl, now)
		}
	}
}

func TestPolicies(t *testing.T) {
	t.Parallel()

	now := time.Unix(18000, 0)
	store := testStore(t, NewMemoryStore())
	store.now = func() time.Time { return now }
	cfg := Config{Store: store, Notifiers: []Notifier{&fake{}}}

	primary, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	secondary := testEngine(t, cfg)
	ctx := t.Context()

	for _, d := range []uint64{0, 1, 9, 10, 47} {
		for _, e := range []*Engine{primary, secondary} {
			e.evaluate(ctx, hp.Event{Journey: "j", Depth: d, Status: 200}, now)
		}
	}

	if len(primary.queue) != 1 || len(secondary.queue) != 0 || (<-primary.queue).Event.Depth != 10 {
		t.Fatal("depth or deduplication")
	}

	now = now.Add(30 * time.Minute)
	secondary.evaluate(ctx, hp.Event{Journey: "j", Depth: 11, Status: 200}, now)

	if len(secondary.queue) != 1 {
		t.Fatal("cooldown")
	}

	testTraffic(t, primary, &now)
	testBudget(t, primary, now)
}

func testTraffic(t *testing.T, primary *Engine, clock *time.Time) {
	t.Helper()
	ctx := t.Context()

	for _, delta := range []int{60, 59, 60, 60, 60} {
		for range delta {
			primary.Observe(ctx, hp.Event{Kind: eventExploration, Timestamp: (*clock), Status: 200})
		}

		primary.persist(ctx)

		(*clock) = clock.Add(time.Minute)
		primary.flush(ctx, clock.Add(2*time.Second))
	}

	if len(primary.queue) != 1 || (<-primary.queue).Count != 180 {
		t.Fatal("traffic windows")
	}
}

func testBudget(t *testing.T, primary *Engine, now time.Time) {
	t.Helper()

	ctx := t.Context()
	for range 2000 {
		primary.Observe(ctx, hp.Event{Kind: "rate_limited", BudgetReason: "rate", Timestamp: now, Status: 429})
	}

	primary.persist(ctx)

	now = now.Add(5 * time.Minute)
	primary.flush(ctx, now.Add(2*time.Second))

	if len(primary.queue) != 1 || (<-primary.queue).Count != 2000 {
		t.Fatal("budget aggregation")
	}

	for range 10 {
		primary.evaluate(ctx, hp.Event{Kind: "render_failed", Status: 503}, now)
	}

	if len(primary.queue) != 1 {
		t.Fatal("failure suppression")
	}
}

type offline struct{}

func (offline) Add(context.Context, string, int64, time.Duration) (int64, error) {
	return 0, alertError("offline")
}

func TestDrain(t *testing.T) {
	t.Parallel()

	sink := &fake{}

	var drops atomic.Int64

	e, err := New(Config{
		Notifiers: []Notifier{sink}, QueueSize: 1, Store: offline{},
		Metric: func(k string, _ time.Duration) {
			if k == "event_drop" {
				drops.Add(1)
			}
		},
	})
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
	t.Parallel()

	policy := DefaultPolicy()
	policy.Depth = 1

	primary, err := New(Config{Policy: policy, Notifiers: []Notifier{&fake{}}})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()

	testStore(t, primary.cfg.Store).now = func() time.Time { return now }
	for _, id := range []string{"one", "one", "two"} {
		primary.Observe(t.Context(), hp.Event{Kind: eventDiscovery, ClientID: id, Status: 200})
		event := <-primary.events
		primary.emit(t.Context(), event.alert, event.key, event.ttl, now)
	}

	if len(primary.queue) != 2 {
		t.Fatal(len(primary.queue))
	}

	now = now.Add(policy.DiscoveryCooldown)
	primary.evaluate(t.Context(), hp.Event{Kind: eventDiscovery, ClientID: "one", Status: 200}, now)

	if len(primary.queue) != 3 {
		t.Fatal("cooldown")
	}
}

func TestBehaviorCooldown(t *testing.T) {
	t.Parallel()

	primary, err := New(Config{Notifiers: []Notifier{&fake{}}})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"one", "one", "two"} {
		primary.Observe(t.Context(), hp.Event{
			Kind: "rate_limited", Status: 429,
			Timestamp: time.Unix(6000, 0), BudgetReason: "client_concurrency", ClientID: id,
			Signals: []hp.Signal{signalBudget},
		})

		select {
		case ev := <-primary.events:
			primary.emit(t.Context(), ev.alert, ev.key, ev.ttl, time.Now())
		default:
			t.Fatal("dropped budget signal")
		}
	}

	if len(primary.queue) != 2 || primary.counts[bucket{"client_concurrency", 20}] != 3 {
		t.Fatal("wrong deduplication or budget")
	}
}

func TestFilters(t *testing.T) {
	t.Parallel()

	cfg := Config{
		Notifiers: []Notifier{&fake{}}, MinSeverity: High,
		AllowedSignals:  []hp.Signal{signalDiscovery, "invalid_references", signalBudget},
		DisabledSignals: []hp.Signal{signalBudget}, SeverityOverrides: map[hp.Signal]Severity{signalDiscovery: Critical},
	}

	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	cfg.AllowedSignals[0] = signalDepth
	cfg.DisabledSignals[0] = signalDiscovery
	cfg.SeverityOverrides[signalDiscovery] = Info

	e.evaluate(t.Context(), hp.Event{
		Kind: eventDiscovery, Status: 200,
		Signals: []hp.Signal{signalDiscovery, "systematic_enumeration", "invalid_references", signalBudget},
	}, time.Now())

	if len(e.criticalQueue) != 1 || len(e.queue) != 0 || (<-e.criticalQueue).Signal != signalDiscovery {
		t.Fatal("filters")
	}

	for _, bad := range []Config{
		{AllowedSignals: []hp.Signal{"unknown"}},
		{MinSeverity: -1},
		{SeverityOverrides: map[hp.Signal]Severity{signalDiscovery: 42}},
		{CriticalQueueSize: -1},
	} {
		bad.Notifiers = cfg.Notifiers

		_, err := New(bad)
		if err == nil {
			t.Fatal("accepted invalid settings")
		}
	}
}

func TestReservedCapacity(t *testing.T) {
	t.Parallel()

	sink := &fake{}
	policy := DefaultPolicy()
	policy.MaxPerMinute = 1
	policy.CriticalMaxPerMinute = 1
	cfg := Config{
		Notifiers: []Notifier{sink}, Store: NewMemoryStore(), Policy: policy, QueueSize: 1,
		CriticalQueueSize: 1,
	}

	e, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"a", "b"} {
		e.Observe(t.Context(), hp.Event{Kind: eventDiscovery, Status: 200, ClientID: id})
	}

	e.Observe(t.Context(), hp.Event{Kind: signalToken, Journey: "j"})

	if len(e.criticalEvents) != 1 || len(e.events) != 1 {
		t.Fatal("capacity")
	}

	err = e.Close(t.Context())
	if err != nil || sink.calls.Load() != 2 {
		t.Fatal(err, sink.calls.Load())
	}
}

func TestIndependentQuotas(t *testing.T) {
	t.Parallel()

	now := time.Unix(18000, 0)
	sink := &fake{}
	policy := DefaultPolicy()
	policy.MaxPerMinute = 1
	policy.CriticalMaxPerMinute = 1
	cfg := Config{Notifiers: []Notifier{sink}, Policy: policy, Store: NewMemoryStore()}
	primary := testEngine(t, cfg)

	secondary := testEngine(t, cfg)
	for _, e := range []*Engine{primary, secondary} {
		e.send(t.Context(), Alert{Severity: High}, now)
	}

	if sink.calls.Load() != 1 {
		t.Fatal("ordinary quota")
	}

	for _, e := range []*Engine{secondary, primary} {
		e.send(t.Context(), Alert{Severity: Critical}, now)
	}

	if sink.calls.Load() != 2 {
		t.Fatal("critical quota")
	}
}

func TestFullStandardQueueAndTokenFallback(t *testing.T) {
	t.Parallel()

	e, err := New(Config{Notifiers: []Notifier{&fake{}}, QueueSize: 1, DisabledSignals: []hp.Signal{signalShared}})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"one", "two"} {
		e.evaluate(t.Context(), hp.Event{Kind: eventDiscovery, Status: 200, ClientID: id}, time.Now())
	}

	e.evaluate(t.Context(), hp.Event{
		Kind: signalToken, CrossClient: true,
		Signals: []hp.Signal{signalShared, signalToken},
	}, time.Now())

	if len(e.queue) != 1 || len(e.criticalQueue) != 1 || (<-e.criticalQueue).Signal != signalToken {
		t.Fatal("lost fallback or shared capacity")
	}
}

func TestConcurrentObservation(t *testing.T) {
	t.Parallel()

	sink := &fake{}

	e, err := New(Config{Notifiers: []Notifier{sink}})
	if err != nil {
		t.Fatal(err)
	}

	e.Start()

	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			e.Observe(t.Context(), hp.Event{Kind: eventDiscovery, Status: 200, ClientID: "client"})
			e.Observe(t.Context(), hp.Event{Kind: signalToken, ClientID: "client", Journey: "one"})
		})
	}

	wg.Wait()

	err = e.Close(t.Context())
	if err != nil || sink.calls.Load() != 2 {
		t.Fatal(err, sink.calls.Load())
	}
}

func TestRejectedEntry(t *testing.T) {
	t.Parallel()

	sink := &fake{}

	e, err := New(Config{Notifiers: []Notifier{sink}})
	if err != nil {
		t.Fatal(err)
	}

	for _, method := range []string{"POST", "PUT", "OPTIONS"} {
		e.Observe(t.Context(), hp.Event{
			Kind: "method_not_allowed", Route: "admin", Method: method,
			Status: 405, ClientID: "one",
		})
	}

	err = e.Close(t.Context())
	if err != nil || sink.calls.Load() != 1 {
		t.Fatal(sink.calls.Load(), err)
	}
}

func TestFirstExploration(t *testing.T) {
	t.Parallel()

	now := time.Now()
	store := testStore(t, NewMemoryStore())
	store.now = func() time.Time { return now }
	cfg := Config{Store: store, Notifiers: []Notifier{&fake{}}}

	primary, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	secondary := testEngine(t, cfg)
	event := hp.Event{
		Kind: eventExploration, Journey: "journey", ClientRef: "A", Depth: 10,
		Method: "HEAD", Status: 200, JourneyExpires: now.Add(2 * time.Hour),
	}
	primary.evaluate(t.Context(), event, now)
	event.Method = "GET"
	event.Depth = 1
	event.Status = 404
	primary.evaluate(t.Context(), event, now)

	if len(primary.queue) != 0 {
		t.Fatal("unsuccessful follow")
	}

	event.Status = 200
	primary.evaluate(t.Context(), event, now)

	if len(primary.queue) != 1 {
		t.Fatal("missing first follow")
	}

	first := <-primary.queue
	if first.Signal != signalFollow || first.Severity != Warning || first.Kind != eventExploration {
		t.Fatal(first)
	}

	checkMilestones(t, secondary, event, now.Add(time.Hour))
}

func checkMilestones(t *testing.T, secondary *Engine, event hp.Event, now time.Time) {
	t.Helper()

	secondary.evaluate(t.Context(), event, now)

	if len(secondary.queue) != 0 {
		t.Fatal("repeated follow")
	}

	event.Depth = 10
	event.Kind = signalDepth
	secondary.evaluate(t.Context(), event, now)

	if len(secondary.queue) != 1 || (<-secondary.queue).Signal != signalDepth {
		t.Fatal("missing milestone")
	}

	event.ClientRef = "B"
	secondary.evaluate(t.Context(), event, now)

	if len(secondary.queue) != 1 || (<-secondary.queue).Signal != signalFollow {
		t.Fatal("shared link")
	}
}

type broken struct{}

func (broken) Destination() string { panic("broken") }

func (broken) Send(context.Context, Alert) error { panic("broken") }

func (broken) Add(context.Context, string, int64, time.Duration) (int64, error) { panic("broken") }

func TestBadCallbacks(t *testing.T) {
	t.Parallel()

	for _, delta := range []Notifier{nil, (*fake)(nil), broken{}} {
		_, err := New(Config{Notifiers: []Notifier{delta}})
		if err == nil {
			t.Fatal("bad notifier")
		}
	}

	sink := new(fake)

	e, err := New(Config{Notifiers: []Notifier{sink}, Store: broken{}, Metric: func(string,
		time.Duration,
	) {
		panic("broken")
	}})
	if err != nil {
		t.Fatal(err)
	}

	e.Observe(t.Context(), hp.Event{Kind: eventDiscovery, Status: 200})

	err = e.Close(t.Context())
	if err != nil || sink.calls.Load() != 1 {
		t.Fatal(err, sink.calls.Load())
	}
}

func TestBoundaryAggregation(t *testing.T) {
	t.Parallel()

	policy := DefaultPolicy()
	policy.BudgetWindow = time.Minute
	now := time.Unix(18000, 0)

	e, err := New(Config{Notifiers: []Notifier{new(fake)}, Policy: policy})
	if err != nil {
		t.Fatal(err)
	}

	e.lastBudget = now.Unix()/60 - 1
	for _, offset := range []int{-1, 0, 1} {
		e.Observe(t.Context(), hp.Event{
			Kind:      "rate_limited",
			Timestamp: now.Add(time.Duration(offset) * time.Millisecond), Status: 429,
		})
	}

	e.persist(t.Context())
	e.flush(t.Context(), now.Add(61*time.Second))

	if len(e.queue) != 2 || (<-e.queue).Count != 1 || (<-e.queue).Count != 2 {
		t.Fatal("miscounted boundary")
	}
}

func TestFixedExpiry(t *testing.T) {
	t.Parallel()

	now := time.Unix(20000, 0)
	memoryStore := testStore(t, NewMemoryStore())
	memoryStore.now = func() time.Time { return now }

	for _, key := range []string{"old", "young", "other"} {
		ttl := time.Minute
		if key == "young" {
			ttl = time.Second
		}

		_, err := memoryStore.Add(t.Context(), key, 1, ttl)
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err := memoryStore.Add(t.Context(), "young", 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(time.Second)

	delta, err := memoryStore.Add(t.Context(), "young", 0, 0)
	if err != nil || delta != 0 || len(memoryStore.entries) != 2 {
		t.Fatal(delta, err, len(memoryStore.entries))
	}
}

func TestFollowCapacityIsolation(t *testing.T) {
	t.Parallel()

	e, err := New(Config{Notifiers: []Notifier{new(fake)}})
	if err != nil {
		t.Fatal(err)
	}

	e.evaluate(t.Context(), hp.Event{
		Kind: eventExploration, Journey: "one", ClientRef: "a",
		Depth: 1, Method: "GET", Status: 200,
	}, time.Now())

	memoryStore := testStore(t, e.cfg.Store)
	if len(memoryStore.follows.entries) != 1 || len(memoryStore.entries) != 0 {
		t.Fatal("follow consumes critical alert capacity")
	}
}

func TestFullFollowPoolPreservesCounterState(t *testing.T) {
	t.Parallel()

	e, err := New(Config{Notifiers: []Notifier{new(fake)}})
	if err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	key := e.prefix + "sent:critical"
	e.add(ctx, key, 1, time.Minute)

	memoryStore := testStore(t, e.cfg.Store)
	for index := range 65536 {
		memoryStore.follows.entries[strconv.Itoa(index)] = counter{}
	}

	if delta := e.add(ctx, e.prefix+"sent:follow:overflow", 1, time.Minute); delta != 1 {
		t.Fatal("missing first follow during overflow")
	}

	if len(testStore(t, e.local).follows.entries) != 1 {
		t.Fatal("missing fallback counter")
	}

	if delta := e.add(ctx, key, 1, time.Minute); delta != 2 {
		t.Fatal("critical cooldown lost during follow overflow")
	}
}

func testStore(t *testing.T, store Store) *memory {
	t.Helper()

	mem, ok := store.(*memory)
	if !ok {
		t.Fatal("expected local store")
	}

	return mem
}

func testEngine(t *testing.T, cfg Config) *Engine {
	t.Helper()

	engine, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return engine
}

func TestFailureDoesNotClaimFollow(t *testing.T) {
	t.Parallel()

	e := testEngine(t, Config{Notifiers: []Notifier{&fake{}}})
	now := time.Now()

	event := hp.Event{Journey: "journey", Method: "GET", Depth: 10, Status: 200}
	for _, kind := range []string{"render_failed", "link_store_failed"} {
		event.Kind = kind

		e.evaluate(t.Context(), event, now)
		e.evaluate(t.Context(), event, now)

		if len(e.queue) != 1 || (<-e.queue).Kind != "failure" {
			t.Fatal("expected one failure alert", kind)
		}
	}

	event.Kind = signalDepth
	e.evaluate(t.Context(), event, now)

	if len(e.queue) != 2 || (<-e.queue).Signal != signalFollow || (<-e.queue).Signal != signalDepth {
		t.Fatal("missing first successful follow or deep milestone")
	}
}
