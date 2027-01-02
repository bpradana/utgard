// Package alerts turns Utgard signals into notifications. It groups repeats, limits the rate and delivers outside the
// request and outside the engine's event queue.
package alerts

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/queue"
	"github.com/bpradana/utgard/internal/track"
)

const (
	defaultCooldown          = 15 * time.Minute
	defaultPerMinute         = 10
	defaultCriticalPerMinute = 10
	defaultQueueSize         = 256

	sendTimeout      = 10 * time.Second
	maxCooldownItems = 65536
)

var (
	errNotifier = errors.New("at least one notifier is required, and none may be nil")
	errLimit    = errors.New("limits must not be negative")
	errSeverity = errors.New("unknown severity")
	errSignal   = errors.New("unknown signal")
	errPanic    = errors.New("notifier panicked")
)

// Alert is one notification.
type Alert struct {
	Severity    Severity
	Guidance    string
	Service     string
	Environment string
	Event       utgard.Event
}

// Notifier delivers an alert. Send must return when ctx ends.
type Notifier interface {
	Send(ctx context.Context, alert Alert) error
}

// Config configures an Engine. Notifiers is required. Zero values use the defaults.
type Config struct {
	Notifiers []Notifier
	// Service and Environment are copied to every alert.
	Service     string
	Environment string
	// MinSeverity drops less severe alerts. Default Info.
	MinSeverity Severity
	// Severities replaces the default severity of a signal.
	Severities map[utgard.Signal]Severity
	// Disabled lists signals that never raise an alert.
	Disabled []utgard.Signal
	// Cooldown is the time in which a signal is sent once for each operation, or for each client without an
	// operation. Default 15 minutes.
	Cooldown time.Duration
	// PerMinute limits alerts below Critical. Default 10.
	PerMinute int
	// CriticalPerMinute limits critical alerts separately. Default 10.
	CriticalPerMinute int
	// QueueSize is the number of alerts that may wait. Critical alerts have a second queue. Default 256.
	QueueSize int
}

// Stats counts alerts since New.
type Stats struct {
	// Delivered and Failed count each notifier separately.
	Delivered, Failed uint64
	// Suppressed alerts were in a cooldown.
	Suppressed uint64
	// Limited alerts exceeded the rate.
	Limited uint64
	// Dropped alerts did not fit in the queue.
	Dropped uint64
}

// Engine is a utgard.Observer.
type Engine struct {
	cfg      Config
	rules    map[utgard.Signal]rule
	queue    *queue.Queue[Alert]
	ordinary *rate.Limiter
	critical *rate.Limiter
	sent     *track.LRU[time.Time] // Used only by the queue's goroutine.

	delivered, failed, suppressed, limited atomic.Uint64
}

// New validates cfg and starts one delivery goroutine. Close the utgard engine first and this one after it.
func New(cfg Config) (*Engine, error) {
	err := cfg.validate()
	if err != nil {
		return nil, err
	}

	active, err := cfg.rules()
	if err != nil {
		return nil, err
	}

	cfg.Cooldown = orDefault(cfg.Cooldown, defaultCooldown)
	created := &Engine{
		cfg:      cfg,
		rules:    active,
		ordinary: perMinute(orDefault(cfg.PerMinute, defaultPerMinute)),
		critical: perMinute(orDefault(cfg.CriticalPerMinute, defaultCriticalPerMinute)),
		sent:     track.NewLRU[time.Time](maxCooldownItems),
	}
	created.cfg.Notifiers = slices.Clone(cfg.Notifiers)
	created.queue = queue.New(orDefault(cfg.QueueSize, defaultQueueSize), created.deliver)

	return created, nil
}

// Observe queues an alert for an event with a signal. It never waits.
func (e *Engine) Observe(_ context.Context, event utgard.Event) {
	active, ok := e.rules[event.Signal]
	if !ok {
		return
	}

	e.queue.Send(Alert{
		Severity:    active.severity,
		Guidance:    active.guidance,
		Service:     e.cfg.Service,
		Environment: e.cfg.Environment,
		Event:       event,
	}, active.severity == Critical)
}

// Stats returns counters since New.
func (e *Engine) Stats() Stats {
	return Stats{
		Delivered:  e.delivered.Load(),
		Failed:     e.failed.Load(),
		Suppressed: e.suppressed.Load(),
		Limited:    e.limited.Load(),
		Dropped:    e.queue.Dropped(),
	}
}

// Close delivers the queued alerts. It returns an error when ctx ends first.
func (e *Engine) Close(ctx context.Context) error {
	err := e.queue.Close(ctx)
	if err != nil {
		return fmt.Errorf("close alerts: %w", err)
	}

	return nil
}

func (c Config) validate() error {
	if len(c.Notifiers) == 0 || slices.Contains(c.Notifiers, nil) {
		return errNotifier
	}

	if min(c.PerMinute, c.CriticalPerMinute, c.QueueSize) < 0 || c.Cooldown < 0 {
		return errLimit
	}

	return c.MinSeverity.validate()
}

func (s Severity) validate() error {
	if s < Info || s > Critical {
		return fmt.Errorf("%d: %w", s, errSeverity)
	}

	return nil
}

// rules returns the signals that may raise an alert.
func (c Config) rules() (map[utgard.Signal]rule, error) {
	active := rules()

	for _, signal := range slices.AppendSeq(slices.Clone(c.Disabled), maps.Keys(c.Severities)) {
		_, known := active[signal]
		if !known {
			return nil, fmt.Errorf("%q: %w", signal, errSignal)
		}
	}

	for signal, severity := range c.Severities {
		err := severity.validate()
		if err != nil {
			return nil, err
		}

		active[signal] = rule{severity: severity, guidance: active[signal].guidance}
	}

	maps.DeleteFunc(active, func(signal utgard.Signal, candidate rule) bool {
		return candidate.severity < c.MinSeverity || slices.Contains(c.Disabled, signal)
	})

	return active, nil
}

func (e *Engine) deliver(ctx context.Context, alert Alert) {
	group := alert.Event.Operation
	if group == "" {
		group = "client " + alert.Event.Client
	}

	key := string(alert.Event.Signal) + " " + group

	last, found := e.sent.Get(key)
	if found && time.Since(last) < e.cfg.Cooldown {
		e.suppressed.Add(1)

		return
	}

	limiter := e.ordinary
	if alert.Severity == Critical {
		limiter = e.critical
	}

	if !limiter.Allow() {
		e.limited.Add(1)

		return
	}

	// Only a delivered alert starts the cooldown, so the next event retries a failed one.
	if e.notify(ctx, alert) {
		e.sent.Put(key, time.Now())
	}
}

// notify reports whether at least one notifier delivered the alert.
func (e *Engine) notify(ctx context.Context, alert Alert) bool {
	reached := false

	for _, notifier := range e.cfg.Notifiers {
		err := send(ctx, notifier, alert)
		if err != nil {
			e.failed.Add(1)

			continue
		}

		e.delivered.Add(1)

		reached = true
	}

	return reached
}

func send(ctx context.Context, notifier Notifier, alert Alert) (err error) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	defer func() {
		if recover() != nil {
			err = errPanic
		}
	}()

	return notifier.Send(ctx, alert) //nolint:wrapcheck // Only its presence matters.
}

func perMinute(count int) *rate.Limiter {
	return rate.NewLimiter(rate.Every(time.Minute/time.Duration(count)), count)
}

func orDefault[N ~int | ~int64](value, fallback N) N {
	if value == 0 {
		return fallback
	}

	return value
}
