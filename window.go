package utgard

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// Evidence describes the measurements behind an active signal.
type Evidence struct {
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
	Requests    uint64
	Uses        uint64
	Depth       uint64
	Limited     uint64
	Invalid     uint64
	Transitions uint64
}

type window struct {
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

func (w *window) add(a Activity, now int64) {
	if len(w.Intervals) == 0 || w.Intervals[len(w.Intervals)-1].Second < now {
		w.Intervals = append(w.Intervals, interval{Second: now})
	}

	b := &w.Intervals[len(w.Intervals)-1]
	b.Requests++

	switch a.Kind {
	case "honeytoken_used":
		b.Uses++
	case "rate_limited":
		b.Limited++
	case "invalid_reference":
		b.Invalid++
	}

	if a.Status != 200 || a.Journey == "" {
		return
	}

	if a.From != "" && a.From != a.Scenario {
		b.Transitions++
	}

	b.Depth = max(b.Depth, a.Depth)

	if w.Seen == nil {
		w.Seen = map[string]int64{}
	}

	remember := func(key string) {
		if _, ok := w.Seen[key]; !ok && len(w.Seen) >= 512 {
			w.Overflow = now
			return
		}

		w.Seen[key] = now
	}
	remember("s" + a.Scenario)
	remember("r" + a.Scenario + "/" + a.Resource)
	remember("j" + a.Journey)

	if a.Kind == "discovery" {
		remember("d" + a.Route)
		remember("a" + a.Journey)
	}
}

func (w *window) summarize(id string, t Thresholds, now int64) ClientSummary {
	s := ClientSummary{ClientID: id, Window: horizon, Incomplete: w.Overflow > now-900}

	var invalid, limited, routes, starts uint64

	for _, b := range w.Intervals {
		if s.Requests == 0 {
			s.FirstSeen = time.Unix(b.Second, 0).UTC()
		}

		s.LastSeen = time.Unix(b.Second, 0).UTC()
		s.Requests += b.Requests
		s.HoneytokenUses += b.Uses
		s.MaximumDepth = max(s.MaximumDepth, b.Depth)

		s.Transitions += b.Transitions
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
		case 's':
			s.Scenarios++
		case 'r':
			s.Resources++
		case 'j':
			s.Journeys++
		case 'a':
			if now-at < 300 {
				starts++
			}
		case 'd':
			s.DiscoveryRoutes++

			if now-at < 300 {
				routes++
			}
		}
	}

	add := func(sig Signal, n uint64, threshold int, d time.Duration) {
		if n >= uint64(max(1, threshold)) {
			s.Signals = append(s.Signals, sig)
			s.Evidence = append(s.Evidence, Evidence{sig, n, uint64(max(1, threshold)), d})
		}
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
	apply := func(w *window) {
		w.prune(now)

		if a != nil {
			previous = w.summarize(id, e.thresholds, now).Signals
			w.add(*a, now)
		}

		current = w.summarize(id, e.thresholds, now)
		current.HistoryTruncated = current.Requests > uint64(max(retained, 0))
	}
	key := e.stateKey("window", id)

	var err error

	if store, ok := e.history.(WindowStore); ok {
		sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		err = store.UpdateWindow(sub, key, horizon, func(data []byte) ([]byte, error) {
			var w window
			if len(data) > 0 {
				if err := json.Unmarshal(data, &w); err != nil {
					return nil, err
				}
			}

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

	e.windows.apply(key, e.limits.Clients, a != nil, apply)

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
