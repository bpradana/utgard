// Package alerts aggregates Utgard events away from the HTTP request path.
package alerts

import (
	"container/heap"
	"context"
	"sync"
	"time"
)

const errStoreFull = alertError("alert store full")

// Store implements atomic fixed-expiration counters. A zero delta reads the value.
type (
	Store interface {
		Add(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error)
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
	store := &memory{mu: sync.Mutex{}, keys: nil, follows: nil, entries: make(map[string]counter), now: time.Now}
	store.follows = &memory{
		mu: sync.Mutex{}, keys: nil, follows: nil, entries: make(map[string]counter),
		now: func() time.Time { return store.now() },
	}

	return store
}

func (m *memory) Add(_ context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()

	err := m.expire(now)
	if err != nil {
		return 0, err
	}

	count, found := m.entries[key]
	if !found {
		if delta == 0 {
			return 0, nil
		}

		if len(m.entries) >= queueLimit {
			return 0, errStoreFull
		}

		count = counter{value: 0, until: now.Add(ttl)}
		m.entries[key] = count
		heap.Push(m, key)
	}

	count.value += delta
	m.entries[key] = count

	return count.value, nil
}

// Fixed expiry means increments never change a key's position in the heap.
func (m *memory) Len() int { return len(m.keys) }

func (m *memory) Less(index, j int) bool {
	return m.entries[m.keys[index]].until.Before(m.entries[m.keys[j]].until)
}

func (m *memory) Swap(index, j int) { m.keys[index], m.keys[j] = m.keys[j], m.keys[index] }

func (m *memory) Push(event any) {
	key, ok := event.(string)
	if !ok {
		panic("invalid heap key")
	}

	m.keys = append(m.keys, key)
}

func (m *memory) Pop() any {
	index := len(m.keys) - 1
	k := m.keys[index]
	m.keys[index] = ""
	m.keys = m.keys[:index]

	return k
}

func (m *memory) expire(now time.Time) error {
	for len(m.keys) > 0 && !now.Before(m.entries[m.keys[0]].until) {
		key, ok := heap.Pop(m).(string)
		if !ok {
			return alertError("invalid heap key")
		}

		delete(m.entries, key)
	}

	return nil
}
