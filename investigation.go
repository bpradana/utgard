package utgard

import (
	"cmp"
	"container/list"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Signal is an observation, never an authorization decision.
type Signal string

// Activity is a minimal investigation record. It excludes credentials and raw request data.
type Activity struct {
	// Count is the number of adjacent rate limits in this second. Zero means one.
	Count       int      `json:",omitempty"`
	Method      string   `json:"Method"`
	Step        string   `json:"Step"`
	Parent      string   `json:"Parent"`
	EntityRef   string   `json:"EntityRef"`
	Edge        string   `json:"Edge"`
	Offered     []string `json:"Offered"`
	CrossClient bool     `json:"CrossClient"`
	Score       float64  `json:"Score"`

	From         string    `json:"From"`
	OriginRef    string    `json:"OriginRef"`
	Selection    string    `json:"Selection"`
	Timestamp    time.Time `json:"Timestamp"`
	Kind         string    `json:"Kind"`
	Route        string    `json:"Route"`
	Journey      string    `json:"Journey"`
	Scenario     string    `json:"Scenario"`
	Resource     string    `json:"Resource"`
	BudgetReason string    `json:"BudgetReason"`
	Preference   string    `json:"Preference"`
	Related      string    `json:"Related"`
	Depth        uint64    `json:"Depth"`
	Status       int       `json:"Status"`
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

func (activity *Activity) occurrences() int {
	if activity.Kind == eventRateLimited {
		return max(1, activity.Count)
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
func WithHistoryLimits(limits HistoryLimits) Option { return func(e *Engine) { e.limits = limits } }

// WithInvestigationStore enables persistence through a host-selected store.
func WithInvestigationStore(s InvestigationStore) Option { return func(e *Engine) { e.history = s } }

// WithThresholds changes behavioral thresholds.
func WithThresholds(thresholds Thresholds) Option {
	return func(e *Engine) { e.thresholds = thresholds }
}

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

	limits, thresholds := &e.limits, &e.thresholds
	limits.Clients = cmp.Or(limits.Clients, 10000)
	limits.PerClient = cmp.Or(limits.PerClient, 64)
	limits.Events = cmp.Or(limits.Events, 100000)
	limits.Retention = cmp.Or(limits.Retention, 24*time.Hour)
	thresholds.Routes = cmp.Or(thresholds.Routes, 3)
	thresholds.Journeys = cmp.Or(thresholds.Journeys, 5)
	thresholds.Scenarios = cmp.Or(thresholds.Scenarios, 3)
	thresholds.Sustained = cmp.Or(thresholds.Sustained, 3)
	thresholds.Deep = cmp.Or(thresholds.Deep, 10)
	thresholds.Invalid = cmp.Or(thresholds.Invalid, 5)

	thresholds.Budget = cmp.Or(thresholds.Budget, 5)
	if min(limits.Clients, limits.PerClient, limits.Events,
		thresholds.Routes, thresholds.Journeys, thresholds.Scenarios, thresholds.Sustained,
		thresholds.Deep, thresholds.Invalid, thresholds.Budget) < 1 {
		return historyError("limits and thresholds must be positive")
	}

	if limits.Retention < time.Second || limits.PerClient > 4096 || limits.Events > 10000000 ||
		limits.Clients > 1000000 || thresholds.Deep < thresholds.Sustained {
		return historyError("invalid history limits or depth thresholds")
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

func (j *journal) drop(key string) {
	items := j.byKey[key]
	j.entries.Remove(items[0])

	items[0] = nil
	if len(items) == 1 {
		delete(j.byKey, key)
	} else {
		j.byKey[key] = items[1:]
	}
}

func (j *journal) merge(key string, activity *Activity) bool {
	if items := j.byKey[key]; activity.Kind == eventRateLimited && len(items) > 0 {
		last := items[len(items)-1]
		prev := activityEntry(last)

		b := &prev.activity
		if b.Kind == activity.Kind && b.Timestamp.Unix() == activity.Timestamp.Unix() &&
			b.Method == activity.Method && b.BudgetReason == activity.BudgetReason {
			b.Count = b.occurrences() + 1

			return true
		}
	}

	return false
}

func (j *journal) appendActivity(key string, activity *Activity, limits HistoryLimits) {
	if len(j.byKey[key]) == 0 && len(j.byKey) >= limits.Clients {
		oldest := activityEntry(j.entries.Front()).key
		for len(j.byKey[oldest]) > 0 {
			j.drop(oldest)
		}
	}

	if len(j.byKey[key]) >= limits.PerClient {
		j.drop(key)
	}

	if j.entries.Len() >= limits.Events {
		j.drop(activityEntry(j.entries.Front()).key)
	}

	j.byKey[key] = append(j.byKey[key], j.entries.PushBack(&entry{key, *activity}))
}

func (j *journal) update(key string, activity *Activity, now time.Time, limits HistoryLimits) ([]Activity, int) {
	j.mu.Lock()
	defer j.mu.Unlock()

	j.expire(now, limits)

	if activity != nil && !j.merge(key, activity) {
		j.appendActivity(key, activity, limits)
	}

	retained := 0

	for _, event := range j.byKey[key] {
		if now.Unix()-activityEntry(event).activity.Timestamp.Unix() < horizonSeconds {
			retained += activityEntry(event).activity.occurrences()
		}
	}

	if activity != nil {
		return nil, retained
	}

	out := make([]Activity, 0, len(j.byKey[key]))
	for _, event := range j.byKey[key] {
		out = append(out, activityEntry(event).activity)
	}

	return out, retained
}

func (e *Engine) activities(ctx context.Context, id string, activity *Activity) ([]Activity, int, error) {
	if id == "" {
		return nil, 0, nil
	}

	now := e.now().UTC()
	key := e.stateKey("history", id)

	limits := e.limits
	if e.history == nil {
		rows, count := e.local.update(key, activity, now, limits)

		return rows, count, nil
	}

	rows, err := e.sharedHistory(ctx, key, activity, now)
	if err == nil {
		return rows, recentCount(rows, now), nil
	}

	e.observe(ctx, Event{Kind: "history_failed", Timestamp: now})

	local, count := e.local.update(key, activity, now, limits)

	return local, count, err
}

func recentCount(rows []Activity, now time.Time) int {
	count := 0

	for _, activity := range rows {
		if now.Unix()-activity.Timestamp.Unix() < horizonSeconds {
			count += activity.occurrences()
		}
	}

	return count
}

func (e *Engine) sharedHistory(ctx context.Context, key string, activity *Activity,
	now time.Time,
) ([]Activity, error) {
	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	rows, err := e.historyRows(sub, key, activity)
	if err != nil {
		return nil, err
	}

	out := make([]Activity, 0, len(rows))
	for _, row := range rows {
		var item Activity

		err := json.Unmarshal([]byte(row), &item)
		if err != nil {
			return nil, fmt.Errorf("decode history: %w", err)
		}

		if now.Sub(item.Timestamp) < e.limits.Retention {
			out = append(out, item)
		}
	}

	return out, nil
}

func (e *Engine) historyRows(sub context.Context, key string, activity *Activity) ([]string, error) {
	if activity == nil {
		rows, err := e.history.History(sub, key, e.limits.PerClient)
		if err != nil {
			return nil, fmt.Errorf("read history: %w", err)
		}

		return rows, nil
	}

	data, err := json.Marshal(activity)
	if err != nil {
		return nil, fmt.Errorf("marshal activity: %w", err)
	}

	appendRow := e.history.Append
	if store, ok := e.history.(LimitedHistoryStore); ok && activity.Kind == eventRateLimited {
		appendRow = store.AppendLimited
	}

	return appendRow(sub, key, string(data), e.limits.PerClient, e.limits.Retention)
}

// ClientHistory returns the most recent limit records oldest first. Zero selects all retained records.
func (e *Engine) ClientHistory(ctx context.Context, id string, limit int) ([]Activity, error) {
	if limit < 0 {
		return nil, historyError("negative history limit")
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

const eventRenderFailed = "render_failed"

// A response hook can map an internal failure to HTTP 200 without delivering a page.
func pageResponse(kind string, status int) bool {
	return status == http.StatusOK && kind != eventRenderFailed && kind != eventLinkStoreFailed
}

func (e *Engine) track(ctx context.Context, event *Event) {
	if event.Method == http.MethodHead || !pageResponse(event.Kind, event.Status) {
		event.Offered = nil
	}

	if event.ClientID == "" {
		return
	}

	// Use the completed response time for history, live counters and replay.
	completed := e.now().UTC()

	event.ClientRef = e.ClientRef(event.ClientID)

	select {
	case e.tracking <- struct{}{}:
		defer func() { <-e.tracking }()
	default:
		event.Behavior.Incomplete = true
		e.windows.apply(e.stateKey("window", event.ClientID), e.limits.Clients, true,
			func(w *window) { w.Overflow = e.now().Unix() })
		e.observe(ctx, Event{
			Kind: "history_dropped", Timestamp: completed,
			ClientRef: event.ClientRef, Journey: event.Journey, Step: event.Step, Behavior: event.Behavior,
		})

		return
	}

	e.trackActivity(ctx, event, completed)
}

func (e *Engine) trackActivity(ctx context.Context, event *Event, completed time.Time) {
	activity := Activity{
		Method: event.Method,
		Step:   event.Step, Parent: event.Parent, EntityRef: event.EntityRef, Edge: event.Edge,
		Offered:     slices.Clone(event.Offered),
		CrossClient: event.CrossClient, Score: event.Score,
		Timestamp: completed, Kind: event.Kind, Route: event.Route, Journey: event.Journey,
		Scenario: event.Scenario, Resource: event.Resource, Depth: event.Depth, Status: event.Status,
		From: event.From, OriginRef: event.OriginRef, Selection: event.Selection,
		BudgetReason: event.BudgetReason, Preference: event.Preference, Related: event.Related,
	}

	_, retained, err := e.activities(ctx, event.ClientID, &activity)
	if err != nil {
		e.windows.apply(e.stateKey("window", event.ClientID), e.limits.Clients, true,
			func(w *window) { w.Overflow = completed.Unix() })
	}

	current, before, measureErr := e.measure(ctx, event.ClientID, &activity, retained)

	current.Incomplete = current.Incomplete || err != nil || measureErr != nil

	e.reportSignals(ctx, event, current, before)
}

func (e *Engine) reportSignals(ctx context.Context, event *Event, current ClientSummary, before []Signal) {
	event.Behavior = Behavior{
		Journeys: current.Journeys, MaximumDepth: current.MaximumDepth,
		Scenarios: current.Scenarios, Entities: current.Entities,
		HistoryTruncated: current.HistoryTruncated, Incomplete: current.Incomplete,
	}

	event.Behavior.Evidence = make([]Evidence, 0, len(current.Evidence))
	for _, measurement := range current.Evidence {
		measurement.Journeys = nil
		event.Behavior.Evidence = append(event.Behavior.Evidence, measurement)
	}

	for _, sig := range current.Signals {
		if slices.Contains(before, sig) {
			continue
		}

		event.Signals = append(event.Signals, sig)

		if e.onSignal != nil {
			e.notifySignal(ctx, current, sig)
		}
	}
}

func (e *Engine) notifySignal(ctx context.Context, current ClientSummary, sig Signal) {
	defer func() {
		if recover() != nil {
			return
		}
	}()

	e.onSignal(ctx, current, sig)
}

func activityEntry(item *list.Element) *entry {
	value, ok := item.Value.(*entry)
	if !ok {
		panic("invalid journal entry")
	}

	return value
}

type historyError string

func (reason historyError) Error() string { return string(reason) }

func (j *journal) expire(now time.Time, limits HistoryLimits) {
	for j.entries.Len() > 0 {
		first := activityEntry(j.entries.Front())
		if first.activity.Timestamp.After(now.Add(-limits.Retention)) {
			break
		}

		j.drop(first.key)
	}
}
