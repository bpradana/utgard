package alerts

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	hp "github.com/bpradana/utgard"
)

// Policy controls thresholds and fixed cooldowns.
type Policy struct {
	DiscoveryCooldown    time.Duration
	Depth                uint64
	TrafficThreshold     int64
	TrafficWindows       int
	DepthCooldown        time.Duration
	TrafficCooldown      time.Duration
	BudgetWindow         time.Duration
	FailureCooldown      time.Duration
	MaxPerMinute         int64
	CriticalMaxPerMinute int64
}

// DefaultPolicy returns conservative per-service defaults.
func DefaultPolicy() Policy {
	return Policy{
		DiscoveryCooldown:    15 * time.Minute,
		Depth:                10,
		TrafficThreshold:     60,
		TrafficWindows:       3,
		DepthCooldown:        30 * time.Minute,
		TrafficCooldown:      15 * time.Minute,
		BudgetWindow:         5 * time.Minute,
		FailureCooldown:      10 * time.Minute,
		MaxPerMinute:         10,
		CriticalMaxPerMinute: 5,
	}
}

// Alert is a single notification or completed-window summary.
type (
	Alert struct {
		Signal      hp.Signal
		Severity    Severity
		Evidence    hp.Evidence
		Guidance    string
		Service     string
		Environment string
		Kind        string
		Reason      string
		Event       hp.Event
		Count       int64
		Window      time.Duration
		Time        time.Time
	}

	// Notifier must respect cancellation and return a stable destination key.
	Notifier interface {
		Send(context.Context, Alert) error
		Destination() string
	}

	// Config selects storage, notification sinks and optional delivery metrics.
	Config struct {
		MinSeverity       Severity
		AllowedSignals    []hp.Signal
		DisabledSignals   []hp.Signal
		SeverityOverrides map[hp.Signal]Severity
		CriticalQueueSize int
		Service           string
		Environment       string
		Timezone          string
		Policy            Policy
		Store             Store
		Notifiers         []Notifier
		QueueSize         int
		Metric            func(string, time.Duration)
	}

	// Engine is an asynchronous observer. Call Start once and Close during shutdown.
	Engine struct {
		cfg            Config
		prefix         string
		loc            *time.Location
		local          Store
		events         chan pending
		criticalEvents chan pending
		criticalQueue  chan Alert
		queue          chan Alert
		stop           chan struct{}
		done           chan struct{}
		once           sync.Once
		closeOnce      sync.Once
		cancel         context.CancelFunc
		fallbackUntil  time.Time
		lastMinute     int64
		lastBudget     int64
		destinations   []string
		countMu        sync.Mutex
		counts         map[bucket]int64
	}
)

// New validates settings without starting workers.
func New(c Config) (*Engine, error) {
	if c.Policy == (Policy{}) {
		c.Policy = DefaultPolicy()
	}

	if c.Policy.DiscoveryCooldown == 0 {
		c.Policy.DiscoveryCooldown = 15 * time.Minute
	}

	if err := c.validateFilters(); err != nil {
		return nil, err
	}

	if c.CriticalQueueSize == 0 {
		c.CriticalQueueSize = 32
	}

	if c.Policy.CriticalMaxPerMinute == 0 {
		c.Policy.CriticalMaxPerMinute = DefaultPolicy().CriticalMaxPerMinute
	}

	if c.CriticalQueueSize < 1 || c.CriticalQueueSize > 65536 || c.Policy.CriticalMaxPerMinute < 1 {
		return nil, errors.New("invalid critical alert limits")
	}

	p := c.Policy
	if c.QueueSize == 0 {
		c.QueueSize = 256
	}

	if c.Store == nil {
		c.Store = NewMemoryStore()
	}

	if c.Timezone == "" {
		c.Timezone = "UTC"
	}

	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return nil, err
	}

	if c.QueueSize < 1 || c.QueueSize > 65536 || p.Depth < 1 || p.DiscoveryCooldown < time.Second || p.TrafficThreshold < 1 || p.TrafficWindows < 1 || p.TrafficWindows > 60 || p.MaxPerMinute < 1 || p.DepthCooldown < time.Second || p.BudgetWindow < time.Second || p.BudgetWindow%time.Second != 0 || p.FailureCooldown < time.Second || p.TrafficCooldown < time.Second || len(c.Notifiers) == 0 {
		return nil, errors.New("invalid alert policy or missing notifier")
	}

	destinations := make([]string, len(c.Notifiers))
	for i, n := range c.Notifiers {
		destinations[i] = destination(n)
		if strings.TrimSpace(destinations[i]) == "" {
			return nil, errors.New("invalid notifier or empty destination")
		}
	}

	return &Engine{
		destinations:   destinations,
		counts:         make(map[bucket]int64),
		cfg:            c,
		loc:            loc,
		prefix:         fmt.Sprintf("utgard:alerts:%q:%q:", c.Service, c.Environment),
		local:          NewMemoryStore(),
		events:         make(chan pending, c.QueueSize),
		criticalEvents: make(chan pending, c.CriticalQueueSize),
		criticalQueue:  make(chan Alert, c.CriticalQueueSize),
		queue:          make(chan Alert, c.QueueSize),
		stop:           make(chan struct{}),
		done:           make(chan struct{}),
	}, nil
}

// Resolve once at startup. Destination is supplied by the host.
func destination(n Notifier) (key string) {
	defer func() { _ = recover() }()

	v := reflect.ValueOf(n)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if v.IsNil() {
			return ""
		}
	}

	return n.Destination()
}

func (e *Engine) metric(kind string, d time.Duration) {
	if e.cfg.Metric != nil {
		defer func() { _ = recover() }()

		e.cfg.Metric(kind, d)
	}
}

// Observe never waits for storage or a network operation.
func (e *Engine) Observe(_ context.Context, v hp.Event) {
	if v.Status != 0 {
		e.count(v)
	}

	rejectedEntry := v.Kind == "method_not_allowed" && v.Route != "" && v.Method != "OPTIONS"
	signals := v.Signals

	client := v.ClientRef
	if client == "" && v.ClientID != "" {
		client = fmt.Sprintf("%x", sha256.Sum256([]byte(v.ClientID)))
	}
	// Only derived references and scalar measurements cross the queue boundary.
	measurements := v.Behavior.Evidence
	v.Behavior.Evidence = nil
	v.ClientID, v.UserAgent, v.Route = "", "", ""
	v.Signals, v.Offered = nil, nil
	p := e.cfg.Policy

	notify := func(sig hp.Signal, kind, key string, ttl time.Duration) {
		r, enabled := e.cfg.classify(sig)
		if !enabled {
			e.metric("filtered", 0)
			return
		}

		a := Alert{Kind: kind, Signal: sig, Severity: r.level, Guidance: r.step, Event: v}
		if kind == "behavior" {
			a.Reason = string(sig)
		}

		for _, m := range measurements {
			if m.Signal == sig {
				m.Journeys = nil
				a.Evidence = m

				break
			}
		}

		if kind == "deep" {
			a.Evidence = hp.Evidence{Signal: sig, Count: v.Depth, Threshold: p.Depth}
		}

		e.enqueue(pending{a, key, ttl})
	}

	// A shared link may be the first step this client has ever taken.
	if v.Method == "GET" && v.Status == 200 && v.Depth > 0 && v.Journey != "" {
		ttl := 24 * time.Hour
		if !v.JourneyExpires.IsZero() {
			ttl = max(time.Second, time.Until(v.JourneyExpires))
		}

		notify("first_exploration", "exploration", "follow:"+client+":"+v.Journey, ttl)
	}

	switch {
	case v.Kind == "discovery" && v.Status == 200, rejectedEntry:
		notify("first_touch", "discovery", "client:"+client, p.DiscoveryCooldown)
	case v.Kind == "honeytoken_used":
		sig := hp.Signal("honeytoken_used")
		if _, enabled := e.cfg.classify("cross_client_credential"); v.CrossClient && enabled {
			sig = "cross_client_credential"
		}

		notify(sig, v.Kind, string(sig)+":"+v.Journey+":"+client, p.DiscoveryCooldown)
	case v.Kind == "render_failed":
		a := Alert{Kind: "failure", Severity: High, Guidance: "Check the renderer, response size and recent scenario changes.", Reason: fmt.Sprintf("HTTP %d", v.Status), Event: v}
		e.enqueue(pending{a, fmt.Sprintf("error:%d:%s:%s", v.Status, v.Scenario, v.Resource), p.FailureCooldown})
	case v.Depth >= p.Depth && v.Status == 200 && v.Journey != "" && (v.Method == "GET" || v.Method == ""):
		notify("deep_exploration", "deep", "journey:"+v.Journey, p.DepthCooldown)
	}

	for _, sig := range signals {
		switch sig {
		case "first_touch", "first_exploration", "deep_exploration", "honeytoken_used", "cross_client_credential":
			continue
		}

		notify(sig, "behavior", "behavior:"+string(sig)+":"+client, p.DiscoveryCooldown)
	}
}

type pending struct {
	alert Alert
	key   string
	ttl   time.Duration
}

func (e *Engine) enqueue(item pending) {
	if item.alert.Severity < e.cfg.MinSeverity {
		e.metric("filtered", 0)
		return
	}

	q, drop := e.events, "event_drop"
	if item.alert.Severity == Critical {
		q, drop = e.criticalEvents, "critical_event_drop"
	}

	select {
	case q <- item:
	default:
		e.metric(drop, 0)
	}
}

// Start launches one evaluator and one sender.
func (e *Engine) Start() {
	e.once.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())
		e.cancel = cancel
		now := time.Now()
		e.lastMinute = now.Unix() / 60

		e.lastBudget = now.Unix() / int64(e.cfg.Policy.BudgetWindow.Seconds())
		go e.deliver(ctx)
		go e.run(ctx)
	})
}

// Close drains queued work until the deadline. Stop producers first.
func (e *Engine) Close(ctx context.Context) error {
	e.Start()
	e.closeOnce.Do(func() { close(e.stop) })

	select {
	case <-ctx.Done():
		e.cancel()
		return ctx.Err()
	case <-e.done:
		e.cancel()
		return nil
	}
}

func (e *Engine) run(ctx context.Context) {
	defer close(e.queue)
	// Closing the standard queue also signals completion of critical production.

	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()

	for ctx.Err() == nil {
		select {
		case now := <-tick.C:
			e.persist(ctx)
			e.flush(ctx, now)

			continue
		case v := <-e.criticalEvents:
			e.emit(ctx, v.alert, v.key, v.ttl, time.Now())
			continue
		default:
		}

		select {
		case v := <-e.criticalEvents:
			e.emit(ctx, v.alert, v.key, v.ttl, time.Now())
		case <-ctx.Done():
			return
		case v := <-e.events:
			e.emit(ctx, v.alert, v.key, v.ttl, time.Now())
		case now := <-tick.C:
			e.persist(ctx)
			e.flush(ctx, now)
		case <-e.stop:
			e.persist(ctx)

			for _, q := range []chan pending{e.criticalEvents, e.events} {
				for len(q) > 0 && ctx.Err() == nil {
					v := <-q
					e.emit(ctx, v.alert, v.key, v.ttl, time.Now())
				}
			}

			return
		}
	}
}

// Keep long-lived follow cooldowns out of the shared pool used by critical alerts.
func (e *Engine) counterStore(store Store, key string) Store {
	if m, ok := store.(*memory); ok && m != nil && m.follows != nil && strings.HasPrefix(key, e.prefix+"sent:follow:") {
		return m.follows
	}

	return store
}

func (e *Engine) add(ctx context.Context, key string, n int64, ttl time.Duration) int64 {
	if time.Now().After(e.fallbackUntil) {
		sub, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		result, err := safeAdd(sub, e.counterStore(e.cfg.Store, key), key, n, ttl)

		cancel()

		if err == nil {
			return result
		}

		// A full memory pool can still read and increment existing counters.
		// Only a backend outage should divert unrelated keys to local storage.
		if !errors.Is(err, errStoreFull) {
			e.fallbackUntil = time.Now().Add(5 * time.Second)
		}
	}

	e.metric("degraded", 0)

	result, err := e.counterStore(e.local, key).Add(ctx, key, n, ttl)
	if err != nil {
		e.metric("store_full", 0)
	}

	return result
}

func safeAdd(ctx context.Context, s Store, key string, n int64, ttl time.Duration) (count int64, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("alert store failed")
		}
	}()

	return s.Add(ctx, key, n, ttl)
}

type bucket struct {
	reason string
	index  int64
}

// Assign counts before batching so a tick spanning a boundary never moves events.
func (e *Engine) count(v hp.Event) {
	at := v.Timestamp
	if at.IsZero() {
		at = time.Now()
	}

	key := bucket{index: at.Unix() / 60}

	e.countMu.Lock()
	if len(e.counts) >= 512 {
		e.countMu.Unlock()
		e.metric("counter_drop", 0)

		return
	}

	e.counts[key]++

	if v.Kind == "rate_limited" {
		reason := v.BudgetReason
		switch reason {
		case "client_rate", "client_concurrency", "concurrency":
		default:
			reason = "rate"
		}

		e.counts[bucket{reason, at.Unix() / int64(e.cfg.Policy.BudgetWindow/time.Second)}]++
	}
	e.countMu.Unlock()
}

func (e *Engine) persist(ctx context.Context) {
	p := e.cfg.Policy
	e.countMu.Lock()
	counts := e.counts
	e.counts = make(map[bucket]int64)
	e.countMu.Unlock()

	for b, n := range counts {
		if b.reason == "" {
			e.add(ctx, e.prefix+fmt.Sprintf("minute:%d", b.index), n, time.Duration(p.TrafficWindows+2)*time.Minute)
		} else {
			e.add(ctx, e.prefix+fmt.Sprintf("budget:%s:%d", b.reason, b.index), n, 3*p.BudgetWindow)
		}
	}
}

func (e *Engine) flush(ctx context.Context, now time.Time) {
	p := e.cfg.Policy
	// Allow replicas a short grace period to finish processing boundary events.
	stamp := now.Add(-time.Second).Unix()
	for minute := max(e.lastMinute+1, stamp/60-1); minute <= stamp/60 && ctx.Err() == nil; minute++ {
		e.lastMinute = minute

		var total int64

		for i := 1; i <= p.TrafficWindows; i++ {
			n := e.add(ctx, e.prefix+fmt.Sprintf("minute:%d", minute-int64(i)), 0, time.Minute)
			if n < p.TrafficThreshold {
				total = 0
				break
			}

			total += n
		}

		if total > 0 {
			e.emit(ctx, Alert{Kind: "traffic", Severity: Warning, Guidance: "Compare traffic with scheduled scans and normal request rates.", Count: total, Window: time.Duration(p.TrafficWindows) * time.Minute}, "traffic", p.TrafficCooldown, now)
		}
	}

	current := stamp / int64(p.BudgetWindow/time.Second)
	for index := max(e.lastBudget+1, current-1); index <= current && ctx.Err() == nil; index++ {
		e.lastBudget = index
		for _, reason := range []string{"rate", "concurrency", "client_rate", "client_concurrency"} {
			key := fmt.Sprintf("budget:%s:%d", reason, index-1)
			if n := e.add(ctx, e.prefix+key, 0, time.Minute); n > 0 {
				e.emit(ctx, Alert{Kind: "budget", Severity: High, Guidance: "Inspect rejection reasons and available generation capacity.", Count: n, Reason: reason, Window: p.BudgetWindow}, key, 2*p.BudgetWindow, now)
			}
		}
	}
}

func (e *Engine) emit(ctx context.Context, a Alert, key string, ttl time.Duration, now time.Time) {
	if a.Severity < e.cfg.MinSeverity {
		e.metric("filtered", 0)
		return
	}

	q, drop := e.queue, "notification_drop"
	if a.Severity == Critical {
		q, drop = e.criticalQueue, "critical_notification_drop"
	}

	if len(q) == cap(q) {
		e.metric(drop, 0)
		return
	}

	if e.add(ctx, e.prefix+"sent:"+key, 1, ttl) != 1 {
		e.metric("cooldown", 0)
		return
	}

	a.Service = e.cfg.Service

	a.Environment = e.cfg.Environment
	if !a.Event.Timestamp.IsZero() {
		now = a.Event.Timestamp
	}

	a.Time = now.In(e.loc)
	// The evaluator is the only producer and checked capacity before claiming the cooldown.
	q <- a
}

func (e *Engine) deliver(ctx context.Context) {
	defer close(e.done)
	// This worker has its own store circuit breaker.
	limiter := Engine{cfg: e.cfg, local: e.local, destinations: e.destinations}

	for ctx.Err() == nil {
		select {
		case a := <-e.criticalQueue:
			limiter.send(ctx, a, time.Now())
			continue
		default:
		}

		select {
		case <-ctx.Done():
			return
		case a := <-e.criticalQueue:
			limiter.send(ctx, a, time.Now())
		case a, ok := <-e.queue:
			if !ok {
				for len(e.criticalQueue) > 0 && ctx.Err() == nil {
					limiter.send(ctx, <-e.criticalQueue, time.Now())
				}

				return
			}

			limiter.send(ctx, a, time.Now())
		}
	}
}

func (e *Engine) send(ctx context.Context, a Alert, now time.Time) {
	for i, n := range e.cfg.Notifiers {
		class, limit := "standard", e.cfg.Policy.MaxPerMinute
		if a.Severity == Critical {
			class, limit = "critical", e.cfg.Policy.CriticalMaxPerMinute
		}

		key := fmt.Sprintf("utgard:alerts:destination:%s:%s:%d", class, e.destinations[i], now.Unix()/60)
		if count := e.add(ctx, key, 1, 2*time.Minute); count < 1 || count > limit {
			e.metric(class+"_limited", 0)
			continue
		}

		start := time.Now()
		err := safeSend(ctx, n, a)

		result := "delivered"
		if err != nil {
			result = "failed"
		}

		e.metric(result, time.Since(start))
	}
}

func safeSend(ctx context.Context, n Notifier, a Alert) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("notifier failed")
		}
	}()

	return n.Send(ctx, a)
}
