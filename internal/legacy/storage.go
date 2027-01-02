package utgard

import (
	"context"
	"sync"
	"time"
)

// DecisionStore persists temporary actions.
type DecisionStore interface {
	Lookup(ctx context.Context, key string) (string, error)
	Save(ctx context.Context, key, value string, ttl time.Duration) error
}

// ReferenceStore atomically retains the first live value and returns it.
type ReferenceStore interface {
	Lookup(ctx context.Context, key string) (string, error)
	LoadOrStore(ctx context.Context, key, value string, ttl time.Duration) (string, error)
}

// WithDecisionStore shares temporary actions.
func WithDecisionStore(s DecisionStore) Option { return func(e *Engine) { e.decisions = s } }

// WithHoneytokenStore shares credential origins independently of decisions.
func WithHoneytokenStore(s ReferenceStore) Option { return func(e *Engine) { e.origins = s } }

// WithLinkStore shares short links and journey assignments.
func WithLinkStore(s ReferenceStore) Option { return func(e *Engine) { e.links = s } }

// WithStoreLimits sets per-engine memory capacities. Zero selects the default.
func WithStoreLimits(decisions, origins, links int) Option {
	return func(e *Engine) { e.limitsState = [3]int{decisions, origins, links} }
}

type item struct {
	value string
	until time.Time
}

type memoryState struct {
	mu         sync.Mutex
	items      map[string]item
	capacity   int
	evictions  uint64
	order      []string
	nextExpiry time.Time
}

func newMemory(n int) *memoryState {
	if n == 0 {
		n = 65536
	}

	return &memoryState{items: map[string]item{}, capacity: n}
}

func (s *memoryState) Lookup(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v := s.items[key]
	if time.Now().Before(v.until) {
		return v.value, nil
	}

	return "", nil
}

func (s *memoryState) Save(_ context.Context, key, value string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	s.expire(now)

	if _, ok := s.items[key]; !ok && len(s.items) >= s.capacity {
		return configError("decision store full")
	}

	s.schedule(now.Add(ttl))
	s.items[key] = item{value, now.Add(ttl)}

	return nil
}

func (s *memoryState) LoadOrStore(_ context.Context, key, value string, ttl time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	s.expire(now)

	if v, ok := s.items[key]; ok {
		return v.value, nil
	}

	if len(s.items) >= s.capacity {
		delete(s.items, s.order[0])
		s.order = s.order[1:]
		s.evictions++
	}

	s.order = append(s.order, key)
	s.schedule(now.Add(ttl))
	s.items[key] = item{value, now.Add(ttl)}

	return value, nil
}

// expire only scans when an item can have expired. The caller holds mu.
func (s *memoryState) expire(now time.Time) {
	if s.nextExpiry.IsZero() || now.Before(s.nextExpiry) {
		return
	}

	s.nextExpiry = time.Time{}
	for k, v := range s.items {
		if !now.Before(v.until) {
			delete(s.items, k)
		} else {
			s.schedule(v.until)
		}
	}

	s.retainLive()
}

func (s *memoryState) retainLive() {
	live := s.order[:0]
	for _, k := range s.order {
		if _, ok := s.items[k]; ok {
			live = append(live, k)
		}
	}

	clear(s.order[len(live):])
	s.order = live
}

func (s *memoryState) schedule(until time.Time) {
	if s.nextExpiry.IsZero() || until.Before(s.nextExpiry) {
		s.nextExpiry = until
	}
}
