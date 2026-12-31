package utgard

import (
	"context"
	"errors"
	"sync"
	"time"
)

// DecisionStore persists temporary actions.
type DecisionStore interface {
	Lookup(context.Context, string) (string, error)
	Save(context.Context, string, string, time.Duration) error
}

// ReferenceStore atomically retains the first live value and returns it.
type ReferenceStore interface {
	Lookup(context.Context, string) (string, error)
	LoadOrStore(context.Context, string, string, time.Duration) (string, error)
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
	mu        sync.Mutex
	items     map[string]item
	capacity  int
	evictions uint64
	order     []string
	sweep     time.Time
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
	if !now.Before(s.sweep) {
		for k, v := range s.items {
			if !now.Before(v.until) {
				delete(s.items, k)
			}
		}

		s.sweep = now.Add(time.Minute)
	}

	if _, ok := s.items[key]; !ok && len(s.items) >= s.capacity {
		return errors.New("decision store full")
	}

	s.items[key] = item{value, now.Add(ttl)}

	return nil
}

func (s *memoryState) LoadOrStore(_ context.Context, key, value string, ttl time.Duration) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if v, ok := s.items[key]; ok {
		if now.Before(v.until) {
			return v.value, nil
		}

		delete(s.items, key)
		s.sweep = time.Time{}
	}

	if !now.Before(s.sweep) || len(s.order) >= s.capacity && len(s.items) < s.capacity {
		live := s.order[:0]
		for _, k := range s.order {
			if now.Before(s.items[k].until) {
				live = append(live, k)
			} else {
				delete(s.items, k)
			}
		}

		s.order = live
		s.sweep = now.Add(time.Minute)
	}

	if len(s.items) >= s.capacity {
		delete(s.items, s.order[0])
		s.order = s.order[1:]
		s.evictions++
	}

	s.order = append(s.order, key)
	s.items[key] = item{value, now.Add(ttl)}

	return value, nil
}
