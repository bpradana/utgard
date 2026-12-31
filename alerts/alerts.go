package alerts

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	hp "github.com/bpradana/utgard"
)

// Policy controls thresholds and fixed cooldowns.
type Policy struct {
	DiscoveryCooldown                                             time.Duration
	Depth                                                         uint64
	TrafficThreshold                                              int64
	TrafficWindows                                                int
	DepthCooldown, TrafficCooldown, BudgetWindow, FailureCooldown time.Duration
	MaxPerMinute                                                  int64
}

// DefaultPolicy returns conservative per-service defaults.
func DefaultPolicy() Policy {
	return Policy{15 * time.Minute, 10, 60, 3, 30 * time.Minute, 15 * time.Minute, 5 * time.Minute, 10 * time.Minute, 10}
}

// Alert is a single notification or completed-window summary.
type (
	Alert struct {
		Service, Environment, Kind, Reason string
		Event                              hp.Event
		Count                              int64
		Window                             time.Duration
		Time                               time.Time
	}

	// Notifier must respect cancellation and return a stable destination key.
	Notifier interface {
		Send(context.Context, Alert) error
		Destination() string
	}

	// Config selects storage, notification sinks and optional delivery metrics.
	Config struct {
		Service, Environment, Timezone string
		Policy                         Policy
		Store                          Store
		Notifiers                      []Notifier
		QueueSize                      int
		Metric                         func(string, time.Duration)
	}

	// Engine is an asynchronous observer. Call Start once and Close during shutdown.
	Engine struct {
		cfg                                                     Config
		prefix                                                  string
		loc                                                     *time.Location
		local                                                   Store
		events                                                  chan hp.Event
		queue                                                   chan Alert
		stop, done                                              chan struct{}
		once, closeOnce                                         sync.Once
		cancel                                                  context.CancelFunc
		fallbackUntil                                           time.Time
		lastMinute, lastBudget                                  int64
		matched, rate, concurrent, clientRate, clientConcurrent atomic.Int64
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

	return &Engine{cfg: c, loc: loc, prefix: fmt.Sprintf("utgard:alerts:%q:%q:", c.Service, c.Environment), local: NewMemoryStore(), events: make(chan hp.Event, c.QueueSize), queue: make(chan Alert, c.QueueSize), stop: make(chan struct{}), done: make(chan struct{})}, nil
}

func (e *Engine) metric(kind string, d time.Duration) {
	if e.cfg.Metric != nil {
		e.cfg.Metric(kind, d)
	}
}

// Observe never waits for storage or a network operation.
func (e *Engine) Observe(_ context.Context, v hp.Event) {
	e.matched.Add(1)

	if v.Kind == "rate_limited" {
		switch v.BudgetReason {
		case "client_rate":
			e.clientRate.Add(1)
		case "client_concurrency":
			e.clientConcurrent.Add(1)
		case "concurrency":
			e.concurrent.Add(1)
		default:
			e.rate.Add(1)
		}

		if len(v.Signals) == 0 {
			return
		}
	}

	if len(v.Signals) == 0 && v.Kind != "honeytoken_used" && (v.Kind != "discovery" || v.Status != 200) && v.Kind != "render_failed" && (v.Depth < e.cfg.Policy.Depth || v.Status != 200 || v.Journey == "") {
		return
	}

	select {
	case e.events <- v:
	default:
		e.metric("event_drop", 0)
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

	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case v := <-e.events:
			e.evaluate(ctx, v, time.Now())
		case now := <-tick.C:
			e.persist(ctx, now)
			e.flush(ctx, now)
		case <-e.stop:
			e.persist(ctx, time.Now())

			for len(e.events) > 0 && ctx.Err() == nil {
				e.evaluate(ctx, <-e.events, time.Now())
			}

			return
		}
	}
}

func (e *Engine) add(ctx context.Context, key string, n int64, ttl time.Duration) int64 {
	if time.Now().After(e.fallbackUntil) {
		sub, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		result, err := e.cfg.Store.Add(sub, key, n, ttl)

		cancel()

		if err == nil {
			return result
		}

		e.fallbackUntil = time.Now().Add(5 * time.Second)
	}

	e.metric("degraded", 0)
	result, _ := e.local.Add(ctx, key, n, ttl)

	return result
}

// Coalesce counters on each replica to bound Redis traffic even during floods.
func (e *Engine) persist(ctx context.Context, now time.Time) {
	p := e.cfg.Policy

	stamp := now.Add(-125 * time.Millisecond).Unix()
	if n := e.matched.Swap(0); n > 0 {
		e.add(ctx, e.prefix+fmt.Sprintf("minute:%d", stamp/60), n, time.Duration(p.TrafficWindows+2)*time.Minute)
	}

	for reason, n := range map[string]int64{"client_rate": e.clientRate.Swap(0), "client_concurrency": e.clientConcurrent.Swap(0), "rate": e.rate.Swap(0), "concurrency": e.concurrent.Swap(0)} {
		if n > 0 {
			e.add(ctx, e.prefix+fmt.Sprintf("budget:%s:%d", reason, stamp/int64(p.BudgetWindow.Seconds())), n, 3*p.BudgetWindow)
		}
	}
}

func (e *Engine) evaluate(ctx context.Context, v hp.Event, now time.Time) {
	p := e.cfg.Policy

	for _, sig := range v.Signals {
		switch sig {
		case "first_touch", "honeytoken_used", "deep_exploration":
			continue
		}

		e.emit(ctx, Alert{Kind: "behavior", Reason: string(sig), Event: v}, "behavior:"+string(sig)+":"+v.ClientID, p.DiscoveryCooldown, now)
	}

	switch {
	case v.Kind == "discovery" && v.Status == 200:
		e.emit(ctx, Alert{Kind: "discovery", Event: v}, "client:"+v.ClientID, p.DiscoveryCooldown, now)
	case v.Kind == "honeytoken_used":
		e.emit(ctx, Alert{Kind: v.Kind, Event: v}, "token:"+v.Journey+":"+v.ClientID, p.DiscoveryCooldown, now)
	case v.Kind == "render_failed":
		e.emit(ctx, Alert{Kind: "failure", Reason: fmt.Sprintf("HTTP %d", v.Status), Event: v}, fmt.Sprintf("error:%d:%s:%s", v.Status, v.Scenario, v.Resource), p.FailureCooldown, now)
	case v.Depth >= p.Depth && v.Journey != "" && v.Status == 200:
		e.emit(ctx, Alert{Kind: "deep", Event: v}, "journey:"+v.Journey, p.DepthCooldown, now)
	}
}

func (e *Engine) flush(ctx context.Context, now time.Time) {
	p := e.cfg.Policy
	// Allow replicas a short grace period to finish processing boundary events.
	stamp := now.Add(-time.Second).Unix()
	if minute := stamp / 60; minute > e.lastMinute {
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
			e.emit(ctx, Alert{Kind: "traffic", Count: total, Window: time.Duration(p.TrafficWindows) * time.Minute}, "traffic", p.TrafficCooldown, now)
		}
	}

	if bucket := stamp / int64(p.BudgetWindow.Seconds()); bucket > e.lastBudget {
		e.lastBudget = bucket
		for _, reason := range []string{"rate", "concurrency", "client_rate", "client_concurrency"} {
			key := fmt.Sprintf("budget:%s:%d", reason, bucket-1)
			if n := e.add(ctx, e.prefix+key, 0, time.Minute); n > 0 {
				e.emit(ctx, Alert{Kind: "budget", Count: n, Reason: reason, Window: p.BudgetWindow}, key, 2*p.BudgetWindow, now)
			}
		}
	}
}

func (e *Engine) emit(ctx context.Context, a Alert, key string, ttl time.Duration, now time.Time) {
	if e.add(ctx, e.prefix+"sent:"+key, 1, ttl) != 1 {
		e.metric("suppressed", 0)
		return
	}

	a.Service = e.cfg.Service

	a.Environment = e.cfg.Environment
	if !a.Event.Timestamp.IsZero() {
		now = a.Event.Timestamp
	}

	a.Time = now.In(e.loc)
	select {
	case e.queue <- a:
	default:
		e.metric("notification_drop", 0)
	}
}

func (e *Engine) deliver(ctx context.Context) {
	defer close(e.done)
	// This worker has its own store circuit breaker.
	limiter := Engine{cfg: e.cfg, local: e.local}
	for a := range e.queue {
		if ctx.Err() != nil {
			return
		}

		for _, n := range e.cfg.Notifiers {
			key := fmt.Sprintf("utgard:alerts:destination:%s:%d", n.Destination(), time.Now().Unix()/60)
			if count := limiter.add(ctx, key, 1, 2*time.Minute); count < 1 || count > e.cfg.Policy.MaxPerMinute {
				e.metric("suppressed", 0)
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
}

func safeSend(ctx context.Context, n Notifier, a Alert) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("notifier failed")
		}
	}()

	return n.Send(ctx, a)
}
