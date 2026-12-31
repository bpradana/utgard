package utgard

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Evidence describes the measurements behind an active signal.
type Evidence struct {
	Elapsed   time.Duration
	Journeys  []string
	Signal    Signal
	Count     uint64
	Threshold uint64
	Window    time.Duration
}

// WindowStore atomically updates opaque rolling counters. The callback can be
// retried. A nil result reads without refreshing expiry.
type WindowStore interface {
	UpdateWindow(ctx context.Context, key string, ttl time.Duration, update func([]byte) ([]byte, error)) error
}

type interval struct {
	Second      int64  `json:"Second"`
	Discoveries uint64 `json:"Discoveries"`
	Requests    uint64 `json:"Requests"`
	Uses        uint64 `json:"Uses"`
	Depth       uint64 `json:"Depth"`
	Limited     uint64 `json:"Limited"`
	Invalid     uint64 `json:"Invalid"`
	Transitions uint64 `json:"Transitions"`
	Revisited   uint64 `json:"Revisited"`
	Pages       uint64 `json:"Pages"`
	Shared      uint64 `json:"Shared"`
}

type example struct {
	Journey string `json:"Journey"`
	Second  int64  `json:"Second"`
	Depth   uint64 `json:"Depth"`
}

type window struct {
	Active    []Signal             `json:"Active"`
	Measured  int64                `json:"Measured"`
	Examples  map[Signal][]example `json:"Examples"`
	Interests map[string]Interest  `json:"Interests"`
	Intervals []interval           `json:"Intervals"`
	Seen      map[string]int64     `json:"Seen"`
	Overflow  int64                `json:"Overflow"`
}

type windows struct {
	sync.Mutex

	clients map[string]*window
	keys    []string
	next    int
}

const horizon = 15 * time.Minute

func (win *window) prune(now int64) {
	cutoff := now - int64(horizon/time.Second)
	for len(win.Intervals) > 0 && win.Intervals[0].Second <= cutoff {
		win.Intervals = win.Intervals[1:]
	}

	for k, at := range win.Seen {
		if at <= cutoff {
			delete(win.Seen, k)
		}
	}
}

func (win *window) sample(signal Signal, activity Activity, now int64) {
	if activity.Journey == "" {
		return
	}

	if win.Examples == nil {
		win.Examples = map[Signal][]example{}
	}

	records := win.Examples[signal]
	for index, r := range records {
		if r.Journey != activity.Journey {
			continue
		}

		if r.superseded(activity.Depth, now) {
			records[index] = example{activity.Journey, now, activity.Depth}
		}

		return
	}

	if len(records) >= maxSignalExamples {
		records = records[1:]
	}

	win.Examples[signal] = append(records, example{activity.Journey, now, activity.Depth})
}

func (win *window) bucket(now int64) *interval {
	// Transactions for simultaneous requests can complete out of order.
	pos := len(win.Intervals) - 1
	switch {
	case pos < 0 || win.Intervals[pos].Second < now:
		win.Intervals = append(win.Intervals, interval{Second: now})
		pos++
	case win.Intervals[pos].Second > now:
		var found bool

		pos, found = slices.BinarySearchFunc(win.Intervals, now, func(bucket interval, second int64) int {
			return cmp.Compare(bucket.Second, second)
		})
		if !found {
			win.Intervals = slices.Insert(win.Intervals, pos, interval{Second: now})
		}
	}

	return &win.Intervals[pos]
}

func (win *window) count(activity Activity, bucket *interval, now int64) {
	if activity.Kind != eventTokenUsed {
		bucket.Requests += uint64(max(1, activity.occurrences()))
	}

	if activity.CrossClient {
		win.sample("cross_client_credential", activity, now)

		bucket.Shared++
	}

	switch activity.Kind {
	case eventTokenUsed:
		bucket.Uses++

		win.sample(eventTokenUsed, activity, now)
	case eventRateLimited:
		bucket.Limited += uint64(max(1, activity.occurrences()))
	case "invalid_reference":
		bucket.Invalid++
	}
}

func (win *window) remember(key string, now int64) {
	if win.Seen == nil {
		win.Seen = map[string]int64{}
	}

	if _, ok := win.Seen[key]; !ok && len(win.Seen) >= 512 {
		win.Overflow = max(win.Overflow, now)

		return
	}

	win.Seen[key] = max(now, win.Seen[key])
}

func (win *window) add(activity Activity, now int64) {
	bucket := win.bucket(now)
	win.count(activity, bucket, now)

	attempt := activity.discoveryAttempt()
	if !attempt && (!pageResponse(activity.Kind, activity.Status) || activity.Journey == "") {
		return
	}

	if activity.Kind == "discovery" || attempt {
		win.sample("first_touch", activity, now)
		win.sample("broad_discovery", activity, now)
		win.sample("repeated_discovery", activity, now)
		win.remember("d"+activity.Route, now)

		bucket.Discoveries++
	}

	if !attempt && activity.Method != http.MethodHead {
		win.visit(activity, bucket, now)
	}
}

func (activity *Activity) discoveryAttempt() bool {
	return activity.Kind == "method_not_allowed" && activity.Route != "" && activity.Method != http.MethodOptions
}

func (win *window) entityVisit(activity Activity, bucket *interval, now int64) {
	if activity.Edge == nextEdge && activity.EntityRef != "" && len(win.Seen) < 512 &&
		win.Seen["e"+activity.EntityRef] == 0 {
		bucket.Pages++

		win.sample("systematic_enumeration", activity, now)
	}

	if activity.EntityRef != "" {
		if _, seen := win.Seen["e"+activity.EntityRef]; seen {
			bucket.Revisited++

			win.sample("repeated_traversal", activity, now)
		}

		win.remember("e"+activity.EntityRef, now)
	}
}

func (win *window) visit(activity Activity, bucket *interval, now int64) {
	win.entityVisit(activity, bucket, now)

	if activity.From != "" && activity.From != activity.Scenario {
		bucket.Transitions++
	}

	bucket.Depth = max(bucket.Depth, activity.Depth)
	if activity.Depth > 0 {
		win.sample("sustained_exploration", activity, now)
		win.sample("deep_exploration", activity, now)
	}

	if win.Seen["s"+activity.Scenario] == 0 {
		win.sample("cross_scenario", activity, now)
	}

	win.sample("focused_exploration", activity, now)
	win.learn(activity, now)
	win.remember("s"+activity.Scenario, now)
	win.remember("r"+activity.Scenario+"/"+activity.Resource, now)

	if activity.Journey != "" {
		win.remember("j"+activity.Journey, now)
	}
}

type measurements struct {
	invalid, limited, routes, starts, shared uint64
	firstPage, lastPage                      int64
}

func (stats *measurements) totals(win *window, summary *ClientSummary, now int64) {
	for _, bucket := range win.Intervals {
		if summary.FirstSeen.IsZero() {
			summary.FirstSeen = time.Unix(bucket.Second, 0).UTC()
		}

		summary.LastSeen = time.Unix(bucket.Second, 0).UTC()
		summary.Requests += bucket.Requests
		summary.HoneytokenUses += bucket.Uses
		summary.MaximumDepth = max(summary.MaximumDepth, bucket.Depth)

		summary.Transitions += bucket.Transitions
		stats.addPages(summary, bucket)
		summary.Revisits += bucket.Revisited

		stats.shared += bucket.Shared
		if now-bucket.Second < discoverySeconds {
			stats.starts += bucket.Discoveries
		}

		if now-bucket.Second < minuteSeconds {
			stats.invalid += bucket.Invalid
			stats.limited += bucket.Limited
		}
	}
}

func (stats *measurements) unique(win *window, summary *ClientSummary, now int64) {
	for k, at := range win.Seen {
		if k == "" {
			continue
		}

		stats.countKey(k[0], at, summary, now)
	}
}

func (stats *measurements) countKey(k byte, at int64, summary *ClientSummary, now int64) {
	switch k {
	case 'e':
		summary.Entities++
	case 's':
		summary.Scenarios++
	case 'r':
		summary.Resources++
	case 'j':
		summary.Journeys++
	case 'd':
		summary.DiscoveryRoutes++

		if now-at < discoverySeconds {
			stats.routes++
		}
	}
}

func (win *window) examplesFor(sig Signal, threshold int, now int64, duration time.Duration) []string {
	var journeys []string

	for _, sample := range win.Examples[sig] {
		if (sig == "deep_exploration" || sig == "sustained_exploration") &&
			sample.Depth < uint64(max(1, threshold)) {
			continue
		}

		if now-sample.Second < int64(duration/time.Second) {
			journeys = append(journeys, sample.Journey)
		}
	}

	return journeys
}

func (stats *measurements) assess(win *window, summary *ClientSummary, thresholds Thresholds, now int64) {
	add := func(sig Signal, count uint64, threshold int, duration time.Duration) {
		if count >= uint64(max(1, threshold)) {
			journeys := win.examplesFor(sig, threshold, now, duration)
			summary.Signals = append(summary.Signals, sig)

			var elapsed time.Duration
			if sig == "systematic_enumeration" {
				elapsed = time.Duration(stats.lastPage-stats.firstPage) * time.Second
			}

			summary.Evidence = append(summary.Evidence, Evidence{
				Elapsed: elapsed, Signal: sig, Count: count,
				Threshold: uint64(max(1, threshold)), Window: duration, Journeys: journeys,
			})
		}
	}
	add("systematic_enumeration", summary.Pages, 5, horizon)
	add("repeated_traversal", summary.Revisits, 3, horizon)
	add("cross_client_credential", stats.shared, 1, horizon)

	if summary.Scenarios == 1 {
		add("focused_exploration", uint64(max(0, summary.Entities)), 5, horizon)
	}

	add("first_touch", uint64(max(0, summary.DiscoveryRoutes)), 1, horizon)
	add("broad_discovery", stats.routes, thresholds.Routes, 5*time.Minute)
	add("repeated_discovery", stats.starts, thresholds.Journeys, 5*time.Minute)
	add("cross_scenario", uint64(max(0, summary.Scenarios)), thresholds.Scenarios, horizon)
	add("sustained_exploration", summary.MaximumDepth, thresholds.Sustained, horizon)
	add("deep_exploration", summary.MaximumDepth, thresholds.Deep, horizon)
	add(eventTokenUsed, summary.HoneytokenUses, 1, horizon)
	add("invalid_references", stats.invalid, thresholds.Invalid, time.Minute)
	add("budget_pressure", stats.limited, thresholds.Budget, time.Minute)
}

func (win *window) summarize(id string, thresholds Thresholds, now int64) ClientSummary {
	summary := ClientSummary{ClientID: id, Window: horizon, Incomplete: win.Overflow > now-horizonSeconds}

	var stats measurements
	stats.totals(win, &summary, now)
	stats.unique(win, &summary, now)
	stats.assess(win, &summary, thresholds, now)
	summary.Feedback = map[string]Interest{}

	for key, v := range win.Interests {
		if now-v.Last < horizonSeconds {
			summary.Feedback[key] = v.at(now)
		}
	}

	return summary
}

func (win *window) prior(id string, thresholds Thresholds, now int64) []Signal {
	if win.Measured == now {
		return win.Active
	}
	// Expired signals can cross again. A signal activated by expiry alone
	// (such as focused exploration) still needs to be reported on this visit.
	active := win.summarize(id, thresholds, now).Signals
	if win.Measured == 0 {
		return active
	}

	return slices.DeleteFunc(active, func(sig Signal) bool { return !slices.Contains(win.Active, sig) })
}

type measurement struct {
	current  ClientSummary
	previous []Signal
}

func (stats *measurement) update(win *window, id string, thresholds Thresholds,
	activity *Activity, retained int, now int64,
) {
	win.prune(now)

	if activity != nil {
		stats.previous = win.prior(id, thresholds, now)
		win.add(*activity, now)
	}

	stats.current = win.summarize(id, thresholds, now)
	if activity != nil {
		win.Active = slices.Clone(stats.current.Signals)
		win.Measured = max(win.Measured, now)
	}

	total := stats.current.Requests + stats.current.HoneytokenUses
	stats.current.HistoryTruncated = total > uint64(max(retained, 0))
	stats.current.Incomplete = stats.current.Incomplete || total < uint64(max(retained, 0))
}

func (e *Engine) storeWindow(ctx context.Context, store WindowStore,
	key string, write bool, apply func(*window),
) error {
	var overflow int64

	e.windows.apply(key, e.limits.Clients, false, func(local *window) { overflow = local.Overflow })

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	err := store.UpdateWindow(sub, key, horizon, func(data []byte) ([]byte, error) {
		var win window
		if len(data) > 0 {
			err := json.Unmarshal(data, &win)
			if err != nil {
				return nil, fmt.Errorf("decode window: %w", err)
			}
		}

		win.Overflow = max(win.Overflow, overflow)
		apply(&win)

		if !write {
			return nil, nil
		}

		return json.Marshal(win)
	})
	if err != nil {
		return fmt.Errorf("update window: %w", err)
	}

	return nil
}

func (e *Engine) measure(ctx context.Context, id string, activity *Activity,
	retained int,
) (ClientSummary, []Signal, error) {
	var stats measurement

	now := e.now().Unix()
	if activity != nil {
		now = activity.Timestamp.Unix()
	}

	apply := func(win *window) { stats.update(win, id, e.thresholds, activity, retained, now) }
	key := e.stateKey("window", id)

	var err error

	if store, ok := e.history.(WindowStore); ok {
		err = e.storeWindow(ctx, store, key, activity != nil, apply)
		if err == nil {
			return stats.current, stats.previous, nil
		}

		e.observe(ctx, Event{Kind: "history_failed", Timestamp: e.now()})
	}

	e.windows.apply(key, e.limits.Clients, activity != nil, func(win *window) {
		if err != nil && activity != nil {
			win.Overflow = max(win.Overflow, now)
		}

		apply(win)
	})

	stats.current.Incomplete = stats.current.Incomplete || err != nil

	return stats.current, stats.previous, err
}

// Keep insertion order so admitting a new client never scans the entire cache.
func (c *windows) apply(key string, capacity int, write bool, fn func(*window)) {
	c.Lock()
	defer c.Unlock()

	if win := c.clients[key]; win != nil {
		fn(win)

		return
	}

	win := &window{}
	fn(win)

	if !write {
		return
	}

	if len(c.keys) < capacity {
		c.keys = append(c.keys, key)
	} else {
		delete(c.clients, c.keys[c.next])
		c.keys[c.next] = key
		c.next = (c.next + 1) % capacity
	}

	c.clients[key] = win
}

func (r example) superseded(depth uint64, now int64) bool {
	return r.Depth < depth || r.Depth == depth && now > r.Second
}

const (
	horizonSeconds    = int64(horizon / time.Second)
	discoverySeconds  = int64(5 * time.Minute / time.Second)
	minuteSeconds     = int64(time.Minute / time.Second)
	maxSignalExamples = 8
)

func (stats *measurements) addPages(summary *ClientSummary, bucket interval) {
	if bucket.Pages > 0 {
		if summary.Pages == 0 {
			stats.firstPage = bucket.Second
		}

		stats.lastPage = bucket.Second
		summary.Pages += bucket.Pages
	}
}
