// Package alerts aggregates Utgard events away from the HTTP request path.
package alerts

import (
	"container/heap"
	"context"
	"errors"
	"sync"
	"time"
)

var errStoreFull = errors.New("alert store full")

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
		keys    []string
		follows *memory
	}
)

// NewMemoryStore returns a process-local store with separate 65536-key pools for first follows and other counters.
func NewMemoryStore() Store {
	m := &memory{entries: make(map[string]counter), now: time.Now}
	m.follows = &memory{entries: make(map[string]counter), now: func() time.Time { return m.now() }}

	return m
}

func (m *memory) Add(_ context.Context, key string, n int64, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	for len(m.keys) > 0 && !now.Before(m.entries[m.keys[0]].until) {
		key := heap.Pop(m).(string)
		delete(m.entries, key)
	}

	c, found := m.entries[key]
	if !found {
		if n == 0 {
			return 0, nil
		}

		if len(m.entries) >= 65536 {
			return 0, errStoreFull
		}

		c = counter{until: now.Add(ttl)}
		m.entries[key] = c
		heap.Push(m, key)
	}

	c.value += n
	m.entries[key] = c

	return c.value, nil
}

// Fixed expiry means increments never change a key's position in the heap.
func (m *memory) Len() int { return len(m.keys) }

func (m *memory) Less(i, j int) bool {
	return m.entries[m.keys[i]].until.Before(m.entries[m.keys[j]].until)
}
func (m *memory) Swap(i, j int) { m.keys[i], m.keys[j] = m.keys[j], m.keys[i] }
func (m *memory) Push(v any)    { m.keys = append(m.keys, v.(string)) }
func (m *memory) Pop() any {
	i := len(m.keys) - 1
	k := m.keys[i]
	m.keys[i] = ""
	m.keys = m.keys[:i]

	return k
}
