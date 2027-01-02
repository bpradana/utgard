package alerts

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	hp "github.com/bpradana/utgard/internal/legacy"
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
		Send(ctx context.Context, alert Alert) error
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

type alertError string

func (reason alertError) Error() string { return string(reason) }

const (
	queueLimit        = 65536
	secondsPerMinute  = 60
	maxTrafficWindows = 60
)

func (config *Config) defaults() {
	if config.Policy == (Policy{}) {
		config.Policy = DefaultPolicy()
	}

	if config.Policy.DiscoveryCooldown == 0 {
		config.Policy.DiscoveryCooldown = DefaultPolicy().DiscoveryCooldown
	}

	if config.CriticalQueueSize == 0 {
		config.CriticalQueueSize = 32
	}

	if config.Policy.CriticalMaxPerMinute == 0 {
		config.Policy.CriticalMaxPerMinute = DefaultPolicy().CriticalMaxPerMinute
	}

	if config.QueueSize == 0 {
		config.QueueSize = 256
	}

	if config.Store == nil {
		config.Store = NewMemoryStore()
	}

	if config.Timezone == "" {
		config.Timezone = "UTC"
	}
}

func (policy Policy) valid() bool {
	return policy.Depth >= 1 && policy.TrafficThreshold >= 1 && policy.TrafficWindows >= 1 &&
		policy.TrafficWindows <= maxTrafficWindows &&
		policy.MaxPerMinute >= 1 && policy.validTimers()
}

func (policy Policy) validTimers() bool {
	return min(policy.DiscoveryCooldown, policy.DepthCooldown, policy.BudgetWindow,
		policy.FailureCooldown, policy.TrafficCooldown) >= time.Second &&
		policy.BudgetWindow%time.Second == 0
}

func (config *Config) validate() error {
	err := config.validateFilters()
	if err != nil {
		return err
	}

	if !validQueueSize(config.CriticalQueueSize) || config.Policy.CriticalMaxPerMinute < 1 {
		return alertError("invalid critical alert limits")
	}

	if !validQueueSize(config.QueueSize) || !config.Policy.valid() || len(config.Notifiers) == 0 {
		return alertError("invalid alert policy or missing notifier")
	}

	return nil
}

// New validates settings without starting workers.
func New(config Config) (*Engine, error) {
	config.defaults()

	err := config.validate()
	if err != nil {
		return nil, err
	}

	loc, err := time.LoadLocation(config.Timezone)
	if err != nil {
		return nil, fmt.Errorf("load timezone: %w", err)
	}

	destinations := make([]string, len(config.Notifiers))
	for index, notifier := range config.Notifiers {
		destinations[index] = destination(notifier)
		if strings.TrimSpace(destinations[index]) == "" {
			return nil, alertError("invalid notifier or empty destination")
		}
	}

	return &Engine{
		destinations:   destinations,
		counts:         make(map[bucket]int64),
		cfg:            config,
		loc:            loc,
		prefix:         fmt.Sprintf("utgard:alerts:%q:%q:", config.Service, config.Environment),
		local:          NewMemoryStore(),
		events:         make(chan pending, config.QueueSize),
		criticalEvents: make(chan pending, config.CriticalQueueSize),
		criticalQueue:  make(chan Alert, config.CriticalQueueSize),
		queue:          make(chan Alert, config.QueueSize),
		stop:           make(chan struct{}),
		done:           make(chan struct{}),
	}, nil
}

// Resolve once at startup. Destination is supplied by the host.
func destination(notifier Notifier) string {
	defer func() {
		if recover() != nil {
			return
		}
	}()

	candidate := reflect.ValueOf(notifier)
	if slices.Contains([]reflect.Kind{
		reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer,
		reflect.Slice,
	}, candidate.Kind()) && candidate.IsNil() {
		return ""
	}

	return notifier.Destination()
}

// Start launches one evaluator and one sender.
func (e *Engine) Start() { e.StartContext(context.Background()) }

// StartContext launches the workers with a lifetime independent of request cancellation.
func (e *Engine) StartContext(parent context.Context) {
	e.once.Do(func() {
		ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
		e.cancel = cancel
		now := time.Now()
		e.lastMinute = now.Unix() / secondsPerMinute

		e.lastBudget = now.Unix() / int64(e.cfg.Policy.BudgetWindow.Seconds())
		go e.deliver(ctx)
		go e.run(ctx)
	})
}

// Close drains queued work until the deadline. Stop producers first.
func (e *Engine) Close(ctx context.Context) error {
	e.StartContext(ctx)
	e.closeOnce.Do(func() { close(e.stop) })

	select {
	case <-ctx.Done():
		e.cancel()

		return fmt.Errorf("close alerts: %w", ctx.Err())
	case <-e.done:
		e.cancel()

		return nil
	}
}

// Observe never waits for storage or a network operation.
func (e *Engine) Observe(_ context.Context, event hp.Event) {
	if event.Status != 0 {
		e.count(event)
	}

	rejectedEntry := event.Kind == "method_not_allowed" && event.Route != "" && event.Method != http.MethodOptions
	signals := event.Signals

	client := event.ClientRef
	if client == "" && event.ClientID != "" {
		client = fmt.Sprintf("%x", sha256.Sum256([]byte(event.ClientID)))
	}
	// Only derived references and scalar measurements cross the queue boundary.
	measurements := event.Behavior.Evidence
	event.Behavior.Evidence = nil
	event.ClientID, event.UserAgent, event.Route = "", "", ""
	event.Signals, event.Offered = nil, nil

	notice := notification{engine: e, event: event, evidence: measurements, client: client}
	if event.Kind == "render_failed" || event.Kind == "link_store_failed" {
		notice.failure()
	} else {
		notice.firstFollow()
		notice.notifyEvent(rejectedEntry)
	}

	notice.behavior(signals)
}

func (e *Engine) metric(kind string, duration time.Duration) {
	if e.cfg.Metric != nil {
		defer func() {
			if recover() != nil {
				return
			}
		}()

		e.cfg.Metric(kind, duration)
	}
}

type notification struct {
	engine   *Engine
	event    hp.Event
	evidence []hp.Evidence
	client   string
}

func (notice *notification) notify(sig hp.Signal, kind, key string, ttl time.Duration) {
	e, event, measurements := notice.engine, notice.event, notice.evidence

	classification, enabled := e.cfg.classify(sig)
	if !enabled {
		e.metric("filtered", 0)

		return
	}

	alert := Alert{
		Kind: kind, Signal: sig, Severity: classification.level,
		Guidance: classification.step, Event: event,
	}
	if kind == "behavior" {
		alert.Reason = string(sig)
	}

	for _, m := range measurements {
		if m.Signal == sig {
			m.Journeys = nil
			alert.Evidence = m

			break
		}
	}

	if kind == "deep" {
		alert.Evidence = hp.Evidence{Signal: sig, Count: event.Depth, Threshold: e.cfg.Policy.Depth}
	}

	e.enqueue(pending{alert, key, ttl})
}

func (notice *notification) firstFollow() {
	event, client := notice.event, notice.client
	// A shared link may be the first step this client has ever taken.
	if event.Method == http.MethodGet && event.Status == 200 && event.Depth > 0 && event.Journey != "" {
		const fallbackTTL = 24 * time.Hour

		ttl := fallbackTTL
		if !event.JourneyExpires.IsZero() {
			ttl = max(time.Second, time.Until(event.JourneyExpires))
		}

		notice.notify(signalFollow, eventExploration, "follow:"+client+":"+event.Journey, ttl)
	}
}

func (notice *notification) deep() bool {
	event := notice.event

	return event.Depth >= notice.engine.cfg.Policy.Depth && event.Status == 200 && event.Journey != "" &&
		(event.Method == http.MethodGet || event.Method == "")
}

func (notice *notification) notifyEvent(rejectedEntry bool) {
	event, e, client := notice.event, notice.engine, notice.client
	policy := e.cfg.Policy

	switch {
	case event.Kind == eventDiscovery && event.Status == 200, rejectedEntry:
		notice.notify(signalDiscovery, eventDiscovery, "client:"+client, policy.DiscoveryCooldown)
	case event.Kind == signalToken:
		sig := hp.Signal(signalToken)
		if _, enabled := e.cfg.classify(signalShared); event.CrossClient && enabled {
			sig = signalShared
		}

		notice.notify(sig, event.Kind, string(sig)+":"+event.Journey+":"+client, policy.DiscoveryCooldown)
	case notice.deep():
		notice.notify(signalDepth, "deep", "journey:"+event.Journey, policy.DepthCooldown)
	}
}

func (notice *notification) failure() {
	event := notice.event
	alert := Alert{
		Kind: "failure", Severity: High,
		Guidance: "Check the renderer, response size and recent scenario changes.",
		Reason:   fmt.Sprintf("HTTP %d", event.Status), Event: event,
	}

	key := fmt.Sprintf("error:%d:%s:%s", event.Status, event.Scenario, event.Resource)
	if event.Kind == "link_store_failed" {
		alert.Guidance = "Check link storage availability, latency and capacity."
		alert.Reason = "link storage, " + alert.Reason
		key = "links:" + key
	}

	notice.engine.enqueue(pending{alert, key, notice.engine.cfg.Policy.FailureCooldown})
}

func (notice *notification) behavior(signals []hp.Signal) {
	client, policy := notice.client, notice.engine.cfg.Policy

	for _, sig := range signals {
		switch sig {
		case signalDiscovery, signalFollow, signalDepth, signalToken, signalShared:
			continue
		}

		notice.notify(sig, "behavior", "behavior:"+string(sig)+":"+client, policy.DiscoveryCooldown)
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

	queue, drop := e.events, "event_drop"
	if item.alert.Severity == Critical {
		queue, drop = e.criticalEvents, "critical_event_drop"
	}

	select {
	case queue <- item:
	default:
		e.metric(drop, 0)
	}
}

func (e *Engine) run(ctx context.Context) {
	defer close(e.queue)
	// Closing the standard queue also signals completion of critical production.

	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()

	for ctx.Err() == nil {
		if e.priority(ctx, tick.C) {
			continue
		}

		select {
		case event := <-e.criticalEvents:
			e.emit(ctx, event.alert, event.key, event.ttl, time.Now())
		case <-ctx.Done():
			return
		case event := <-e.events:
			e.emit(ctx, event.alert, event.key, event.ttl, time.Now())
		case now := <-tick.C:
			e.persist(ctx)
			e.flush(ctx, now)
		case <-e.stop:
			e.drain(ctx)

			return
		}
	}
}

func (e *Engine) drain(ctx context.Context) {
	e.persist(ctx)

	for _, queue := range []chan pending{e.criticalEvents, e.events} {
		for len(queue) > 0 && ctx.Err() == nil {
			event := <-queue
			e.emit(ctx, event.alert, event.key, event.ttl, time.Now())
		}
	}
}

// Keep long-lived follow cooldowns out of the shared pool used by critical alerts.
func (e *Engine) counterStore(store Store, key string) Store {
	if m, ok := store.(*memory); ok && m != nil && m.follows != nil &&
		strings.HasPrefix(key, e.prefix+"sent:follow:") {
		return m.follows
	}

	return store
}

func (e *Engine) add(ctx context.Context, key string, delta int64, ttl time.Duration) int64 {
	if time.Now().After(e.fallbackUntil) {
		sub, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		result, err := safeAdd(sub, e.counterStore(e.cfg.Store, key), key, delta, ttl)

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

	result, err := e.counterStore(e.local, key).Add(ctx, key, delta, ttl)
	if err != nil {
		e.metric("store_full", 0)
	}

	return result
}

func safeAdd(ctx context.Context, store Store, key string, delta int64, ttl time.Duration) (int64, error) {
	var count int64

	err := guardStore(func() error {
		var failure error

		count, failure = store.Add(ctx, key, delta, ttl)
		if failure != nil {
			return fmt.Errorf("alert counter: %w", failure)
		}

		return nil
	})

	return count, err
}

func guardStore(add func() error) (err error) {
	defer func() {
		if recover() != nil {
			err = alertError("alert store failed")
		}
	}()

	return add()
}

type bucket struct {
	reason string
	index  int64
}

// Assign counts before batching so a tick spanning a boundary never moves events.
func (e *Engine) count(event hp.Event) {
	at := event.Timestamp
	if at.IsZero() {
		at = time.Now()
	}

	key := bucket{index: at.Unix() / secondsPerMinute}

	e.countMu.Lock()

	const counterLimit = 512
	if len(e.counts) >= counterLimit {
		e.countMu.Unlock()
		e.metric("counter_drop", 0)

		return
	}

	e.counts[key]++

	if event.Kind == "rate_limited" {
		reason := event.BudgetReason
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
	policy := e.cfg.Policy
	e.countMu.Lock()
	counts := e.counts
	e.counts = make(map[bucket]int64)
	e.countMu.Unlock()

	for b, delta := range counts {
		if b.reason == "" {
			e.add(ctx, e.prefix+fmt.Sprintf("minute:%d", b.index), delta,
				time.Duration(policy.TrafficWindows+2)*time.Minute)
		} else {
			e.add(ctx, e.prefix+fmt.Sprintf("budget:%s:%d", b.reason, b.index), delta, 3*policy.BudgetWindow)
		}
	}
}

func (e *Engine) flush(ctx context.Context, now time.Time) {
	stamp := now.Add(-time.Second).Unix()
	e.flushTraffic(ctx, now, stamp)
	e.flushBudget(ctx, now, stamp)
}

func (e *Engine) flushTraffic(ctx context.Context, now time.Time, stamp int64) {
	policy := e.cfg.Policy
	// Allow replicas a short grace period to finish processing boundary events.
	latest := stamp / secondsPerMinute
	for minute := max(e.lastMinute+1, latest-1); minute <= latest && ctx.Err() == nil; minute++ {
		e.lastMinute = minute

		total := e.trafficCount(ctx, minute)
		if total > 0 {
			e.emit(ctx, Alert{
				Kind: "traffic", Severity: Warning,
				Guidance: "Compare traffic with scheduled scans and normal request rates.", Count: total,
				Window: time.Duration(policy.TrafficWindows) * time.Minute,
			}, "traffic", policy.TrafficCooldown, now)
		}
	}
}

func (e *Engine) flushBudget(ctx context.Context, now time.Time, stamp int64) {
	policy := e.cfg.Policy

	current := stamp / int64(policy.BudgetWindow/time.Second)
	for index := max(e.lastBudget+1, current-1); index <= current && ctx.Err() == nil; index++ {
		e.lastBudget = index
		for _, reason := range []string{"rate", "concurrency", "client_rate", "client_concurrency"} {
			key := fmt.Sprintf("budget:%s:%d", reason, index-1)
			if delta := e.add(ctx, e.prefix+key, 0, time.Minute); delta > 0 {
				e.emit(ctx, Alert{
					Kind: "budget", Severity: High,
					Guidance: "Inspect rejection reasons and available generation capacity.", Count: delta,
					Reason: reason, Window: policy.BudgetWindow,
				}, key, 2*policy.BudgetWindow, now)
			}
		}
	}
}

func (e *Engine) emit(ctx context.Context, alert Alert, key string, ttl time.Duration, now time.Time) {
	if alert.Severity < e.cfg.MinSeverity {
		e.metric("filtered", 0)

		return
	}

	queue, drop := e.queue, "notification_drop"
	if alert.Severity == Critical {
		queue, drop = e.criticalQueue, "critical_notification_drop"
	}

	if len(queue) == cap(queue) {
		e.metric(drop, 0)

		return
	}

	if e.add(ctx, e.prefix+"sent:"+key, 1, ttl) != 1 {
		e.metric("cooldown", 0)

		return
	}

	alert.Service = e.cfg.Service

	alert.Environment = e.cfg.Environment
	if !alert.Event.Timestamp.IsZero() {
		now = alert.Event.Timestamp
	}

	alert.Time = now.In(e.loc)
	// The evaluator is the only producer and checked capacity before claiming the cooldown.
	queue <- alert
}

func (e *Engine) deliver(ctx context.Context) {
	defer close(e.done)
	// This worker has its own store circuit breaker.
	limiter := Engine{cfg: e.cfg, local: e.local, destinations: e.destinations}

	for ctx.Err() == nil {
		select {
		case alert := <-e.criticalQueue:
			limiter.send(ctx, alert, time.Now())

			continue
		default:
		}

		select {
		case <-ctx.Done():
			return
		case alert := <-e.criticalQueue:
			limiter.send(ctx, alert, time.Now())
		case alert, ok := <-e.queue:
			if !ok {
				e.drainCritical(ctx, &limiter)

				return
			}

			limiter.send(ctx, alert, time.Now())
		}
	}
}

func (e *Engine) send(ctx context.Context, alert Alert, now time.Time) {
	for index, notifier := range e.cfg.Notifiers {
		class, limit := "standard", e.cfg.Policy.MaxPerMinute
		if alert.Severity == Critical {
			class, limit = "critical", e.cfg.Policy.CriticalMaxPerMinute
		}

		key := fmt.Sprintf("utgard:alerts:destination:%s:%s:%d", class, e.destinations[index],
			now.Unix()/secondsPerMinute)
		if count := e.add(ctx, key, 1, 2*time.Minute); count < 1 || count > limit {
			e.metric(class+"_limited", 0)

			continue
		}

		start := time.Now()
		err := safeSend(ctx, notifier, alert)

		result := "delivered"
		if err != nil {
			result = "failed"
		}

		e.metric(result, time.Since(start))
	}
}

func safeSend(ctx context.Context, notifier Notifier, alert Alert) (err error) {
	defer func() {
		if recover() != nil {
			err = alertError("notifier failed")
		}
	}()

	err = notifier.Send(ctx, alert)
	if err != nil {
		return fmt.Errorf("notify: %w", err)
	}

	return nil
}

func validQueueSize(size int) bool { return size >= 1 && size <= queueLimit }

func (e *Engine) priority(ctx context.Context, ticks <-chan time.Time) bool {
	select {
	case now := <-ticks:
		e.persist(ctx)
		e.flush(ctx, now)

		return true
	case event := <-e.criticalEvents:
		e.emit(ctx, event.alert, event.key, event.ttl, time.Now())

		return true
	default:
		return false
	}
}

func (e *Engine) trafficCount(ctx context.Context, minute int64) int64 {
	policy := e.cfg.Policy

	var total int64

	for index := 1; index <= policy.TrafficWindows; index++ {
		delta := e.add(ctx, e.prefix+fmt.Sprintf("minute:%d", minute-int64(index)), 0, time.Minute)
		if delta < policy.TrafficThreshold {
			total = 0

			break
		}

		total += delta
	}

	return total
}

func (e *Engine) drainCritical(ctx context.Context, limiter *Engine) {
	for len(e.criticalQueue) > 0 && ctx.Err() == nil {
		limiter.send(ctx, <-e.criticalQueue, time.Now())
	}
}

const (
	eventExploration = "exploration"
	eventDiscovery   = "discovery"
	signalBudget     = "budget_pressure"
	signalDiscovery  = "first_touch"
	signalToken      = "honeytoken_used"
	signalFollow     = "first_exploration"
	signalDepth      = "deep_exploration"
	signalShared     = "cross_client_credential"
)
