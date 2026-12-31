// Package alerts aggregates Utgard events away from the HTTP request path.
package alerts

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Store implements atomic fixed-expiration counters. A zero delta reads the value.
type (
	Store interface {
		Add(context.Context, string, int64, time.Duration) (int64, error)
	}

	counter struct {
		value int64
		until time.Time
	}

	memory struct {
		mu      sync.Mutex
		entries map[string]counter
		now     func() time.Time
		sweep   time.Time
	}
)

// NewMemoryStore returns a process-local store capped at 65536 active keys.
func NewMemoryStore() Store { return &memory{entries: make(map[string]counter), now: time.Now} }

func (m *memory) Add(_ context.Context, key string, n int64, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	if !now.Before(m.sweep) {
		for k, c := range m.entries {
			if !now.Before(c.until) {
				delete(m.entries, k)
			}
		}

		m.sweep = now.Add(time.Minute)
	}

	c := m.entries[key]
	if !now.Before(c.until) {
		if n == 0 {
			return 0, nil
		}

		if len(m.entries) >= 65536 {
			return 0, errors.New("alert store full")
		}

		c = counter{until: now.Add(ttl)}
	}

	c.value += n
	m.entries[key] = c

	return c.value, nil
}
