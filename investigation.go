package utgard

import (
	"cmp"
	"container/list"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Signal is an observation, never an authorization decision.
type Signal string

// Activity is a minimal investigation record. It excludes credentials and raw request data.
type Activity struct {
	// Count is the number of adjacent rate limits in this second. Zero means one.
	Count       int `json:",omitempty"`
	Method      string
	Step        string
	Parent      string
	EntityRef   string
	Edge        string
	Offered     []string
	CrossClient bool
	Score       float64

	From         string
	OriginRef    string
	Selection    string
	Timestamp    time.Time
	Kind         string
	Route        string
	Journey      string
	Scenario     string
	Resource     string
	BudgetReason string
	Preference   string
	Related      string
	Depth        uint64
	Status       int
}

// Behavior captures recent client measurements at event time, without history or feedback.
type Behavior struct {
	Journeys         uint64
	MaximumDepth     uint64
	Scenarios        int
	Entities         int
	HistoryTruncated bool
	Incomplete       bool
	Evidence         []Evidence
}

// ClientSummary describes retained activity in the last fifteen minutes.
type ClientSummary struct {
	Entities int
	Feedback map[string]Interest
	Revisits uint64
	Pages    uint64

	Window           time.Duration
	Transitions      uint64
	HistoryTruncated bool
	Incomplete       bool
	Evidence         []Evidence
	ClientID         string
	FirstSeen        time.Time
	LastSeen         time.Time
	Requests         uint64
	Journeys         uint64
	MaximumDepth     uint64
	HoneytokenUses   uint64
	DiscoveryRoutes  int
	Scenarios        int
	Resources        int
	Signals          []Signal
}

// Thresholds configures counts for behavior signals. Zero uses the default.
type Thresholds struct {
	Routes    int
	Journeys  int
	Scenarios int
	Sustained int
	Deep      int
	Invalid   int
	Budget    int
}

// HistoryLimits controls bounded retention.
type HistoryLimits struct {
	Clients   int
	PerClient int
	Events    int
	Retention time.Duration
}

// InvestigationStore keeps bounded JSON activity streams under opaque client keys.
// Append atomically returns the updated stream, oldest first.
type InvestigationStore interface {
	Append(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error)
	History(ctx context.Context, key string, limit int) ([]string, error)
}

// LimitedHistoryStore optionally merges consecutive matching rate limits
// within a UTC second. It returns the same bounded snapshot as Append.
type LimitedHistoryStore interface {
	AppendLimited(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error)
}

func (a *Activity) occurrences() int {
	if a.Kind == "rate_limited" {
		return max(1, a.Count)
	}

	return 1
}

type investigation struct {
	windows    windows
	tracking   chan struct{}
	history    InvestigationStore
	local      journal
	limits     HistoryLimits
	thresholds Thresholds
	adaptive   bool
	policy     NavigationPolicy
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
	if e.now == nil {
		e.now = time.Now
	}

	e.windows.clients = map[string]*window{}
	e.tracking = make(chan struct{}, e.budget.MaxConcurrency)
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

func (j *journal) update(key string, a *Activity, now time.Time, l HistoryLimits) ([]Activity, int) {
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
		first := j.entries.Front().Value.(*entry)
		if first.activity.Timestamp.After(now.Add(-l.Retention)) {
			break
		}

		drop(first.key)
	}

	merged := false

	if items := j.byKey[key]; a != nil && a.Kind == "rate_limited" && len(items) > 0 {
		last := items[len(items)-1]
		prev := last.Value.(*entry)

		b := &prev.activity
		if b.Kind == a.Kind && b.Timestamp.Unix() == a.Timestamp.Unix() && b.Method == a.Method && b.BudgetReason == a.BudgetReason {
			b.Count = b.occurrences() + 1
			merged = true
		}
	}

	if a != nil && !merged {
		if len(j.byKey[key]) == 0 && len(j.byKey) >= l.Clients {
			oldest := j.entries.Front().Value.(*entry).key
			for len(j.byKey[oldest]) > 0 {
				drop(oldest)
			}
		}

		if len(j.byKey[key]) >= l.PerClient {
			drop(key)
		}

		if j.entries.Len() >= l.Events {
			drop(j.entries.Front().Value.(*entry).key)
		}

		j.byKey[key] = append(j.byKey[key], j.entries.PushBack(&entry{key, *a}))
	}

	retained := 0

	for _, v := range j.byKey[key] {
		if now.Unix()-v.Value.(*entry).activity.Timestamp.Unix() < 900 {
			retained += v.Value.(*entry).activity.occurrences()
		}
	}

	if a != nil {
		return nil, retained
	}

	out := make([]Activity, 0, len(j.byKey[key]))
	for _, v := range j.byKey[key] {
		out = append(out, v.Value.(*entry).activity)
	}

	return out, retained
}

func (e *Engine) activities(ctx context.Context, id string, a *Activity) ([]Activity, int, error) {
	if id == "" {
		return nil, 0, nil
	}

	now := e.now().UTC()
	key := e.stateKey("history", id)

	l := e.limits
	if e.history == nil {
		rows, n := e.local.update(key, a, now, l)
		return rows, n, nil
	}

	rows, err := e.sharedHistory(ctx, key, a, now)
	if err == nil {
		return rows, recentCount(rows, now), nil
	}

	e.observe(ctx, Event{Kind: "history_failed", Timestamp: now})

	local, n := e.local.update(key, a, now, l)

	return local, n, err
}

func recentCount(rows []Activity, now time.Time) int {
	n := 0

	for _, a := range rows {
		if now.Unix()-a.Timestamp.Unix() < 900 {
			n += a.occurrences()
		}
	}

	return n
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

		appendRow := e.history.Append
		if store, ok := e.history.(LimitedHistoryStore); ok && a.Kind == "rate_limited" {
			appendRow = store.AppendLimited
		}

		rows, err = appendRow(sub, key, string(data), e.limits.PerClient, e.limits.Retention)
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

	rows, _, err := e.activities(ctx, id, nil)
	if limit > 0 && len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}

	for i := range rows {
		rows[i].Offered = slices.Clone(rows[i].Offered)
	}

	return rows, err
}

// ClientSummary returns recent activity for an opaque host identity.
func (e *Engine) ClientSummary(ctx context.Context, id string) (ClientSummary, error) {
	rows, err := e.ClientHistory(ctx, id, 0)
	current, _, measureErr := e.measure(ctx, id, nil, recentCount(rows, e.now()))
	current.Incomplete = current.Incomplete || err != nil

	return current, errors.Join(err, measureErr)
}

func (e *Engine) track(ctx context.Context, v *Event) {
	if v.ClientID == "" {
		return
	}

	// Use the completed response time for history, live counters and replay.
	completed := e.now().UTC()

	if v.Method == "HEAD" || v.Status != 200 {
		v.Offered = nil
	}

	v.ClientRef = e.ClientRef(v.ClientID)

	select {
	case e.tracking <- struct{}{}:
		defer func() { <-e.tracking }()
	default:
		v.Behavior.Incomplete = true
		e.windows.apply(e.stateKey("window", v.ClientID), e.limits.Clients, true, func(w *window) { w.Overflow = e.now().Unix() })
		e.observe(ctx, Event{Kind: "history_dropped", Timestamp: completed, ClientRef: v.ClientRef, Journey: v.Journey, Step: v.Step, Behavior: v.Behavior})

		return
	}

	a := Activity{
		Method: v.Method,
		Step:   v.Step, Parent: v.Parent, EntityRef: v.EntityRef, Edge: v.Edge, Offered: slices.Clone(v.Offered),
		CrossClient: v.CrossClient, Score: v.Score,
		Timestamp: completed, Kind: v.Kind, Route: v.Route, Journey: v.Journey,
		Scenario: v.Scenario, Resource: v.Resource, Depth: v.Depth, Status: v.Status,
		From: v.From, OriginRef: v.OriginRef, Selection: v.Selection,
		BudgetReason: v.BudgetReason, Preference: v.Preference, Related: v.Related,
	}

	_, retained, err := e.activities(ctx, v.ClientID, &a)
	if err != nil {
		e.windows.apply(e.stateKey("window", v.ClientID), e.limits.Clients, true, func(w *window) { w.Overflow = completed.Unix() })
	}

	current, before, _ := e.measure(ctx, v.ClientID, &a, retained)

	current.Incomplete = current.Incomplete || err != nil

	v.Behavior = Behavior{
		Journeys: current.Journeys, MaximumDepth: current.MaximumDepth,
		Scenarios: current.Scenarios, Entities: current.Entities,
		HistoryTruncated: current.HistoryTruncated, Incomplete: current.Incomplete,
	}

	v.Behavior.Evidence = make([]Evidence, 0, len(current.Evidence))
	for _, measurement := range current.Evidence {
		measurement.Journeys = nil
		v.Behavior.Evidence = append(v.Behavior.Evidence, measurement)
	}

	for _, sig := range current.Signals {
		if slices.Contains(before, sig) {
			continue
		}

		v.Signals = append(v.Signals, sig)

		if e.onSignal != nil {
			func() { defer func() { _ = recover() }(); e.onSignal(ctx, current, sig) }()
		}
	}
}
