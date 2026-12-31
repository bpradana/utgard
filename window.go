package utgard

import (
	"cmp"
	"context"
	"encoding/json"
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
	UpdateWindow(context.Context, string, time.Duration, func([]byte) ([]byte, error)) error
}

type interval struct {
	Second      int64
	Discoveries uint64
	Requests    uint64
	Uses        uint64
	Depth       uint64
	Limited     uint64
	Invalid     uint64
	Transitions uint64
	Revisited   uint64
	Pages       uint64
	Shared      uint64
}

type example struct {
	Journey string
	Second  int64
	Depth   uint64
}

type window struct {
	Active    []Signal
	Measured  int64
	Examples  map[Signal][]example
	Interests map[string]Interest
	Intervals []interval
	Seen      map[string]int64
	Overflow  int64
}

type windows struct {
	sync.Mutex
	clients map[string]*window
	keys    []string
	next    int
}

const horizon = 15 * time.Minute

func (w *window) prune(now int64) {
	cutoff := now - int64(horizon/time.Second)
	for len(w.Intervals) > 0 && w.Intervals[0].Second <= cutoff {
		w.Intervals = w.Intervals[1:]
	}

	for k, at := range w.Seen {
		if at <= cutoff {
			delete(w.Seen, k)
		}
	}
}

func (w *window) sample(signal Signal, a Activity, now int64) {
	if a.Journey == "" {
		return
	}

	if w.Examples == nil {
		w.Examples = map[Signal][]example{}
	}

	records := w.Examples[signal]
	for i, r := range records {
		if r.Journey == a.Journey {
			if r.Depth < a.Depth || r.Depth == a.Depth && now > r.Second {
				records[i] = example{a.Journey, now, a.Depth}
			}

			return
		}
	}

	if len(records) >= 8 {
		records = records[1:]
	}

	w.Examples[signal] = append(records, example{a.Journey, now, a.Depth})
}

func (w *window) add(a Activity, now int64) {
	// Transactions for simultaneous requests can complete out of order.
	pos := len(w.Intervals) - 1
	switch {
	case pos < 0 || w.Intervals[pos].Second < now:
		w.Intervals = append(w.Intervals, interval{Second: now})
		pos++
	case w.Intervals[pos].Second > now:
		var found bool

		pos, found = slices.BinarySearchFunc(w.Intervals, now, func(b interval, t int64) int { return cmp.Compare(b.Second, t) })
		if !found {
			w.Intervals = slices.Insert(w.Intervals, pos, interval{Second: now})
		}
	}

	b := &w.Intervals[pos]

	if a.Kind != "honeytoken_used" {
		b.Requests += uint64(max(1, a.occurrences()))
	}

	if a.CrossClient {
		w.sample("cross_client_credential", a, now)
	}

	if a.CrossClient {
		b.Shared++
	}

	switch a.Kind {
	case "honeytoken_used":
		b.Uses++

		w.sample("honeytoken_used", a, now)
	case "rate_limited":
		b.Limited += uint64(max(1, a.occurrences()))
	case "invalid_reference":
		b.Invalid++
	}

	attempt := a.Kind == "method_not_allowed" && a.Route != "" && a.Method != "OPTIONS"
	if !attempt && (a.Status != 200 || a.Journey == "") {
		return
	}

	if w.Seen == nil {
		w.Seen = map[string]int64{}
	}

	remember := func(key string) {
		if _, ok := w.Seen[key]; !ok && len(w.Seen) >= 512 {
			w.Overflow = max(w.Overflow, now)
			return
		}

		w.Seen[key] = max(now, w.Seen[key])
	}

	if a.Kind == "discovery" || attempt {
		w.sample("first_touch", a, now)
		w.sample("broad_discovery", a, now)
		w.sample("repeated_discovery", a, now)
		remember("d" + a.Route)

		b.Discoveries++

		if attempt {
			return
		}
	}

	if a.Method == "HEAD" {
		return
	}

	if a.From != "" && a.From != a.Scenario {
		b.Transitions++
	}

	b.Depth = max(b.Depth, a.Depth)

	if a.Edge == "next" && a.EntityRef != "" && len(w.Seen) < 512 && w.Seen["e"+a.EntityRef] == 0 {
		b.Pages++

		w.sample("systematic_enumeration", a, now)
	}

	if a.EntityRef != "" {
		if _, seen := w.Seen["e"+a.EntityRef]; seen {
			b.Revisited++

			w.sample("repeated_traversal", a, now)
		}

		remember("e" + a.EntityRef)
	}

	if a.Depth > 0 {
		w.sample("sustained_exploration", a, now)
		w.sample("deep_exploration", a, now)
	}

	if w.Seen["s"+a.Scenario] == 0 {
		w.sample("cross_scenario", a, now)
	}

	w.sample("focused_exploration", a, now)
	w.learn(a, now)
	remember("s" + a.Scenario)
	remember("r" + a.Scenario + "/" + a.Resource)

	if a.Journey != "" {
		remember("j" + a.Journey)
	}
}

func (w *window) summarize(id string, t Thresholds, now int64) ClientSummary {
	s := ClientSummary{ClientID: id, Window: horizon, Incomplete: w.Overflow > now-900}

	var (
		invalid, limited, routes, starts, shared uint64
		firstPage, lastPage                      int64
	)

	for _, b := range w.Intervals {
		if s.FirstSeen.IsZero() {
			s.FirstSeen = time.Unix(b.Second, 0).UTC()
		}

		s.LastSeen = time.Unix(b.Second, 0).UTC()
		s.Requests += b.Requests
		s.HoneytokenUses += b.Uses
		s.MaximumDepth = max(s.MaximumDepth, b.Depth)

		s.Transitions += b.Transitions
		if b.Pages > 0 {
			if s.Pages == 0 {
				firstPage = b.Second
			}

			lastPage = b.Second
			s.Pages += b.Pages
		}

		s.Revisits += b.Revisited

		shared += b.Shared
		if now-b.Second < 300 {
			starts += b.Discoveries
		}

		if now-b.Second < 60 {
			invalid += b.Invalid
			limited += b.Limited
		}
	}

	for k, at := range w.Seen {
		if k == "" {
			continue
		}

		switch k[0] {
		case 'e':
			s.Entities++
		case 's':
			s.Scenarios++
		case 'r':
			s.Resources++
		case 'j':
			s.Journeys++
		case 'd':
			s.DiscoveryRoutes++

			if now-at < 300 {
				routes++
			}
		}
	}

	add := func(sig Signal, n uint64, threshold int, d time.Duration) {
		if n >= uint64(max(1, threshold)) {
			var journeys []string

			for _, sample := range w.Examples[sig] {
				if (sig == "deep_exploration" || sig == "sustained_exploration") && sample.Depth < uint64(max(1, threshold)) {
					continue
				}

				if now-sample.Second < int64(d/time.Second) {
					journeys = append(journeys, sample.Journey)
				}
			}

			s.Signals = append(s.Signals, sig)

			var elapsed time.Duration
			if sig == "systematic_enumeration" {
				elapsed = time.Duration(lastPage-firstPage) * time.Second
			}

			s.Evidence = append(s.Evidence, Evidence{Elapsed: elapsed, Signal: sig, Count: n, Threshold: uint64(max(1, threshold)), Window: d, Journeys: journeys})
		}
	}
	s.Feedback = map[string]Interest{}

	for key, v := range w.Interests {
		if now-v.Last < 900 {
			s.Feedback[key] = v.at(now)
		}
	}

	add("systematic_enumeration", s.Pages, 5, horizon)
	add("repeated_traversal", s.Revisits, 3, horizon)
	add("cross_client_credential", shared, 1, horizon)

	if s.Scenarios == 1 {
		add("focused_exploration", uint64(max(0, s.Entities)), 5, horizon)
	}

	add("first_touch", uint64(max(0, s.DiscoveryRoutes)), 1, horizon)
	add("broad_discovery", routes, t.Routes, 5*time.Minute)
	add("repeated_discovery", starts, t.Journeys, 5*time.Minute)
	add("cross_scenario", uint64(max(0, s.Scenarios)), t.Scenarios, horizon)
	add("sustained_exploration", s.MaximumDepth, t.Sustained, horizon)
	add("deep_exploration", s.MaximumDepth, t.Deep, horizon)
	add("honeytoken_used", s.HoneytokenUses, 1, horizon)
	add("invalid_references", invalid, t.Invalid, time.Minute)
	add("budget_pressure", limited, t.Budget, time.Minute)

	return s
}

func (e *Engine) measure(ctx context.Context, id string, a *Activity, retained int) (ClientSummary, []Signal, error) {
	var (
		current  ClientSummary
		previous []Signal
	)

	now := e.now().Unix()
	if a != nil {
		now = a.Timestamp.Unix()
	}

	apply := func(w *window) {
		w.prune(now)

		if a != nil {
			previous = w.Active
			if w.Measured != now {
				// Expired signals can cross again. A signal activated by expiry alone
				// (such as focused exploration) still needs to be reported on this visit.
				active := w.summarize(id, e.thresholds, now).Signals
				if w.Measured == 0 {
					previous = active
				} else {
					previous = slices.DeleteFunc(active, func(sig Signal) bool { return !slices.Contains(w.Active, sig) })
				}
			}

			w.add(*a, now)
		}

		current = w.summarize(id, e.thresholds, now)
		if a != nil {
			w.Active = slices.Clone(current.Signals)
			w.Measured = max(w.Measured, now)
		}

		total := current.Requests + current.HoneytokenUses
		current.HistoryTruncated = total > uint64(max(retained, 0))
		current.Incomplete = current.Incomplete || total < uint64(max(retained, 0))
	}
	key := e.stateKey("window", id)

	var err error

	if store, ok := e.history.(WindowStore); ok {
		var overflow int64

		e.windows.apply(key, e.limits.Clients, false, func(local *window) { overflow = local.Overflow })

		sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		err = store.UpdateWindow(sub, key, horizon, func(data []byte) ([]byte, error) {
			var w window
			if len(data) > 0 {
				if err := json.Unmarshal(data, &w); err != nil {
					return nil, err
				}
			}

			w.Overflow = max(w.Overflow, overflow)
			apply(&w)

			if a == nil {
				return nil, nil
			}

			return json.Marshal(w)
		})
		if err == nil {
			return current, previous, nil
		}

		e.observe(ctx, Event{Kind: "history_failed", Timestamp: e.now()})
	}

	e.windows.apply(key, e.limits.Clients, a != nil, func(w *window) {
		if err != nil && a != nil {
			w.Overflow = max(w.Overflow, now)
		}

		apply(w)
	})

	current.Incomplete = current.Incomplete || err != nil

	return current, previous, err
}

// Keep insertion order so admitting a new client never scans the entire cache.
func (c *windows) apply(key string, capacity int, write bool, fn func(*window)) {
	c.Lock()
	defer c.Unlock()

	if w := c.clients[key]; w != nil {
		fn(w)
		return
	}

	w := &window{}
	fn(w)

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

	c.clients[key] = w
}
