package track

import (
	"context"
	"slices"
	"sync"
	"time"
)

// MaxMembers is the largest size of a set. Every detection needs fewer.
const MaxMembers = 16

// Memory is the process-local store. When it is full, it forgets the entry that was used least recently.
type Memory struct {
	lock    sync.Mutex
	entries *LRU[*state]
}

type state struct {
	members []string
	value   string
	until   time.Time
}

// NewMemory returns a store with at most limit sets and values.
func NewMemory(limit int) *Memory {
	return &Memory{entries: NewLRU[*state](limit)}
}

// Len returns the number of sets and values, including expired ones that were not replaced yet.
func (m *Memory) Len() int {
	m.lock.Lock()
	defer m.lock.Unlock()

	return m.entries.Len()
}

// Add puts member in a set, renews the set, and returns its size and whether member is new. A full set stays as it is.
func (m *Memory) Add(_ context.Context, set, member string, ttl time.Duration) (int, bool, error) {
	m.lock.Lock()
	defer m.lock.Unlock()

	current, ok := m.live(set)
	if !ok {
		current = &state{}
		m.entries.Put(set, current)
	}

	current.until = time.Now().Add(ttl)

	if len(current.members) >= MaxMembers || slices.Contains(current.members, member) {
		return len(current.members), false, nil
	}

	current.members = append(current.members, member)

	return len(current.members), true, nil
}

// Put sets a value.
func (m *Memory) Put(_ context.Context, key, value string, ttl time.Duration) error {
	m.lock.Lock()
	defer m.lock.Unlock()

	m.entries.Put(key, &state{value: value, until: time.Now().Add(ttl)})

	return nil
}

// Get returns a value that has not expired.
func (m *Memory) Get(_ context.Context, key string) (string, bool, error) {
	m.lock.Lock()
	defer m.lock.Unlock()

	current, ok := m.live(key)
	if !ok {
		return "", false, nil
	}

	return current.value, true, nil
}

func (m *Memory) live(key string) (*state, bool) {
	current, ok := m.entries.Get(key)

	return current, ok && time.Now().Before(current.until)
}
