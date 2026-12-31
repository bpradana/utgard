package utgard

import (
	"cmp"
	"container/list"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Signal is an observation, never an authorization decision.
type Signal string

// Activity is a minimal investigation record. It excludes credentials and raw request data.
type Activity struct {
	Timestamp                                                                   time.Time
	Kind, Route, Journey, Scenario, Resource, BudgetReason, Preference, Related string
	Depth                                                                       uint64
	Status                                                                      int
}

// ClientSummary describes retained activity in the last fifteen minutes.
type ClientSummary struct {
	ClientID                                         string
	FirstSeen, LastSeen                              time.Time
	Requests, Journeys, MaximumDepth, HoneytokenUses uint64
	DiscoveryRoutes, Scenarios, Resources            int
	Signals                                          []Signal
}

// Thresholds configures counts for behavior signals. Zero uses the default.
type Thresholds struct {
	Routes, Journeys, Scenarios, Sustained, Deep, Invalid, Budget int
}

// HistoryLimits controls bounded retention.
type HistoryLimits struct {
	Clients, PerClient, Events int
	Retention                  time.Duration
}

// InvestigationStore keeps bounded JSON activity streams under opaque client keys.
// Append atomically returns the updated stream, oldest first.
type InvestigationStore interface {
	Append(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error)
	History(ctx context.Context, key string, limit int) ([]string, error)
}

type investigation struct {
	history    InvestigationStore
	local      journal
	limits     HistoryLimits
	thresholds Thresholds
	adaptive   bool
	onSignal   func(context.Context, ClientSummary, Signal)
	now        func() time.Time
}

// WithHistoryLimits sets investigation capacity. Zero fields use defaults.
func WithHistoryLimits(l HistoryLimits) Option { return func(e *Engine) { e.limits = l } }

// WithInvestigationStore enables persistence through a host-selected store.
func WithInvestigationStore(s InvestigationStore) Option { return func(e *Engine) { e.history = s } }

// WithThresholds changes behavioral thresholds.
func WithThresholds(t Thresholds) Option { return func(e *Engine) { e.thresholds = t } }

// WithAdaptiveBehavior lets prior successful exploration influence optional links on new journeys.
func WithAdaptiveBehavior(on bool) Option { return func(e *Engine) { e.adaptive = on } }

// WithOnSignal receives newly crossed thresholds.
func WithOnSignal(f func(context.Context, ClientSummary, Signal)) Option {
	return func(e *Engine) { e.onSignal = f }
}

func (e *Engine) initHistory() error {
	e.now = time.Now
	e.local.byKey = map[string][]*list.Element{}

	l, t := &e.limits, &e.thresholds
	l.Clients = cmp.Or(l.Clients, 10000)
	l.PerClient = cmp.Or(l.PerClient, 64)
	l.Events = cmp.Or(l.Events, 100000)
	l.Retention = cmp.Or(l.Retention, 24*time.Hour)
	t.Routes = cmp.Or(t.Routes, 3)
	t.Journeys = cmp.Or(t.Journeys, 5)
	t.Scenarios = cmp.Or(t.Scenarios, 3)
	t.Sustained = cmp.Or(t.Sustained, 3)
	t.Deep = cmp.Or(t.Deep, 10)
	t.Invalid = cmp.Or(t.Invalid, 5)

	t.Budget = cmp.Or(t.Budget, 5)
	if min(l.Clients, l.PerClient, l.Events, t.Routes, t.Journeys, t.Scenarios, t.Sustained, t.Deep, t.Invalid, t.Budget) < 1 {
		return fmt.Errorf("limits and thresholds must be positive")
	}

	if l.Retention < time.Second || l.PerClient > 4096 || l.Events > 10000000 || l.Clients > 1000000 || t.Deep < t.Sustained {
		return fmt.Errorf("invalid history limits or depth thresholds")
	}

	return nil
}

type journal struct {
	mu      sync.Mutex
	entries list.List
	byKey   map[string][]*list.Element
}

type entry struct {
	key      string
	activity Activity
}

func (j *journal) update(key string, a *Activity, now time.Time, l HistoryLimits) []Activity {
	j.mu.Lock()
	defer j.mu.Unlock()

	drop := func(k string) {
		items := j.byKey[k]
		j.entries.Remove(items[0])

		items[0] = nil
		if len(items) == 1 {
			delete(j.byKey, k)
		} else {
			j.byKey[k] = items[1:]
		}
	}

	for j.entries.Len() > 0 {
		first := j.entries.Front().Value.(entry)
		if first.activity.Timestamp.After(now.Add(-l.Retention)) {
			break
		}

		drop(first.key)
	}

	if a != nil {
		if len(j.byKey[key]) == 0 && len(j.byKey) >= l.Clients {
			oldest := j.entries.Front().Value.(entry).key
			for len(j.byKey[oldest]) > 0 {
				drop(oldest)
			}
		}

		if len(j.byKey[key]) >= l.PerClient {
			drop(key)
		}

		if j.entries.Len() >= l.Events {
			drop(j.entries.Front().Value.(entry).key)
		}

		j.byKey[key] = append(j.byKey[key], j.entries.PushBack(entry{key, *a}))
	}

	out := make([]Activity, 0, len(j.byKey[key]))
	for _, v := range j.byKey[key] {
		out = append(out, v.Value.(entry).activity)
	}

	return out
}

func (e *Engine) activities(ctx context.Context, id string, a *Activity) ([]Activity, error) {
	if id == "" {
		return nil, nil
	}

	now := e.now().UTC()
	key := e.stateKey("history", id)

	l := e.limits
	if e.history == nil {
		return e.local.update(key, a, now, l), nil
	}

	rows, err := e.sharedHistory(ctx, key, a, now)
	if err == nil {
		return rows, nil
	}

	e.observe(ctx, Event{Kind: "history_failed", Timestamp: now})

	return e.local.update(key, a, now, l), err
}

func (e *Engine) sharedHistory(ctx context.Context, key string, a *Activity, now time.Time) ([]Activity, error) {
	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	var (
		rows []string
		err  error
	)
	if a == nil {
		rows, err = e.history.History(sub, key, e.limits.PerClient)
	} else {
		data, _ := json.Marshal(a)
		rows, err = e.history.Append(sub, key, string(data), e.limits.PerClient, e.limits.Retention)
	}

	if err != nil {
		return nil, err
	}

	out := make([]Activity, 0, len(rows))
	for _, row := range rows {
		var item Activity
		if err := json.Unmarshal([]byte(row), &item); err != nil {
			return nil, err
		}

		if now.Sub(item.Timestamp) < e.limits.Retention {
			out = append(out, item)
		}
	}

	return out, nil
}

// ClientHistory returns the most recent limit records oldest first. Zero selects all retained records.
func (e *Engine) ClientHistory(ctx context.Context, id string, limit int) ([]Activity, error) {
	if limit < 0 {
		return nil, fmt.Errorf("negative history limit")
	}

	rows, err := e.activities(ctx, id, nil)
	if limit > 0 && len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}

	return rows, err
}

// ClientSummary returns recent activity for an opaque host identity.
func (e *Engine) ClientSummary(ctx context.Context, id string) (ClientSummary, error) {
	rows, err := e.ClientHistory(ctx, id, 0)
	return e.summary(id, rows, e.now()), err
}

func (e *Engine) summary(id string, rows []Activity, now time.Time) ClientSummary {
	s := ClientSummary{ClientID: id}
	routes, journeys, scenarios, resources := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	recent, starts := map[string]bool{}, map[string]bool{}
	invalid, budget := 0, 0

	for _, v := range rows {
		age := now.Sub(v.Timestamp)
		if age >= 15*time.Minute {
			continue
		}

		if s.Requests == 0 {
			s.FirstSeen = v.Timestamp
		}

		s.LastSeen = v.Timestamp

		s.Requests++
		if v.Kind == "honeytoken_used" {
			s.HoneytokenUses++
		}

		if age < time.Minute {
			if v.Kind == "invalid_reference" {
				invalid++
			}

			if v.Kind == "rate_limited" {
				budget++
			}
		}

		if v.Status != 200 || v.Journey == "" {
			continue
		}

		journeys[v.Journey] = true
		scenarios[v.Scenario] = true
		resources[v.Scenario+"/"+v.Resource] = true

		s.MaximumDepth = max(s.MaximumDepth, v.Depth)
		if v.Kind == "discovery" {
			routes[v.Route] = true
			if age < 5*time.Minute {
				recent[v.Route] = true
				starts[v.Journey] = true
			}
		}
	}

	s.Journeys = uint64(len(journeys))
	s.DiscoveryRoutes = len(routes)
	s.Scenarios = len(scenarios)
	s.Resources = len(resources)
	t := e.thresholds
	add := func(ok bool, name Signal) {
		if ok {
			s.Signals = append(s.Signals, name)
		}
	}
	add(len(routes) > 0, "first_touch")
	add(len(recent) >= t.Routes, "broad_discovery")
	add(len(starts) >= t.Journeys, "repeated_discovery")
	add(len(scenarios) >= t.Scenarios, "cross_scenario")
	add(s.MaximumDepth >= uint64(max(0, t.Sustained)), "sustained_exploration")
	add(s.MaximumDepth >= uint64(max(0, t.Deep)), "deep_exploration")
	add(s.HoneytokenUses > 0, "honeytoken_used")
	add(invalid >= t.Invalid, "invalid_references")
	add(budget >= t.Budget, "budget_pressure")

	return s
}

func (e *Engine) track(ctx context.Context, v *Event) {
	if v.ClientID == "" {
		return
	}

	a := Activity{Timestamp: e.now().UTC(), Kind: v.Kind, Route: v.Route, Journey: v.Journey, Scenario: v.Scenario, Resource: v.Resource, Depth: v.Depth, Status: v.Status, BudgetReason: v.BudgetReason, Preference: v.Preference, Related: v.Related}

	rows, _ := e.activities(ctx, v.ClientID, &a)
	if len(rows) == 0 {
		return
	}

	current := e.summary(v.ClientID, rows, a.Timestamp)

	before := e.summary(v.ClientID, rows[:len(rows)-1], a.Timestamp)
	for _, sig := range current.Signals {
		if slices.Contains(before.Signals, sig) {
			continue
		}

		v.Signals = append(v.Signals, sig)

		if e.onSignal != nil {
			func() { defer func() { _ = recover() }(); e.onSignal(ctx, current, sig) }()
		}
	}
}

func (e *Engine) preference(ctx context.Context, id string) string {
	if !e.adaptive || id == "" {
		return ""
	}

	rows, err := e.ClientHistory(ctx, id, 0)
	if err != nil {
		return ""
	}

	for i := len(rows) - 1; i >= 0; i-- {
		a := rows[i]
		if a.Status == 200 && a.Depth > 0 && e.now().Sub(a.Timestamp) < 15*time.Minute {
			return a.Scenario
		}
	}

	return ""
}
