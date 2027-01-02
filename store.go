package utgard

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/bpradana/utgard/internal/track"
)

const (
	storeTimeout = 250 * time.Millisecond
	storeRetry   = 5 * time.Second
)

var errStorePanic = errors.New("store panicked")

// Store shares tracking and decisions between replicas. It must be safe for concurrent use and must return when ctx
// ends. The engine never calls it while a request waits, and continues with local tracking when it fails. Keys are
// hashes and never contain a client reference. An implementation may put a prefix in front of them.
type Store interface {
	// Add puts member in a set, sets the time to live of the whole set, and returns the set's size and whether member
	// is new. Sets stay small: an implementation may ignore new members after 16.
	Add(ctx context.Context, set, member string, ttl time.Duration) (size int, added bool, err error)
	Put(ctx context.Context, key, value string, ttl time.Duration) error
	Get(ctx context.Context, key string) (value string, found bool, err error)
}

// fallbackStore always keeps local state and prefers the answer of the shared store.
type fallbackStore struct {
	local    *track.Memory
	shared   Store // Nil without a shared store.
	retryAt  atomic.Int64
	degraded atomic.Bool
}

func (s *fallbackStore) add(ctx context.Context, set, member string, ttl time.Duration) (int, bool) {
	size, added, _ := s.local.Add(ctx, set, member, ttl) //nolint:errcheck // Memory never fails.

	s.try(ctx, func(ctx context.Context) error {
		sharedSize, sharedAdded, err := s.shared.Add(ctx, set, member, ttl)
		if err == nil {
			size, added = sharedSize, sharedAdded
		}

		return err //nolint:wrapcheck // Only its presence matters.
	})

	return size, added
}

func (s *fallbackStore) put(ctx context.Context, key, value string, ttl time.Duration) {
	_ = s.local.Put(ctx, key, value, ttl) //nolint:errcheck // Memory never fails.

	s.try(ctx, func(ctx context.Context) error {
		return s.shared.Put(ctx, key, value, ttl)
	})
}

// confirm is put for a caller who waits and must know whether the shared store has the value. It also tries during an
// outage.
func (s *fallbackStore) confirm(ctx context.Context, key, value string, ttl time.Duration) error {
	_ = s.local.Put(ctx, key, value, ttl) //nolint:errcheck // Memory never fails.

	if s.shared == nil {
		return nil
	}

	err := guard(func() error { return s.shared.Put(ctx, key, value, ttl) })
	if err != nil {
		return fmt.Errorf("this replica has changed, but the store did not confirm it for the others: %w", err)
	}

	return nil
}

func (s *fallbackStore) get(ctx context.Context, key string) (string, bool) {
	value, found, _ := s.local.Get(ctx, key) //nolint:errcheck // Memory never fails.

	s.try(ctx, func(ctx context.Context) error {
		sharedValue, sharedFound, err := s.shared.Get(ctx, key)
		if err == nil && sharedFound {
			value, found = sharedValue, true
		}

		return err //nolint:wrapcheck // Only its presence matters.
	})

	return value, found
}

// try calls the shared store. After a failure it waits before the next attempt, so an outage costs little time.
func (s *fallbackStore) try(ctx context.Context, call func(context.Context) error) {
	if s.shared == nil || time.Now().UnixNano() < s.retryAt.Load() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()

	err := guard(func() error { return call(ctx) })
	if err != nil {
		s.retryAt.Store(time.Now().Add(storeRetry).UnixNano())
	}

	s.degraded.Store(err != nil)
}

func guard(call func() error) (err error) {
	defer func() {
		reason := recover()
		if reason != nil {
			err = fmt.Errorf("%w: %v", errStorePanic, reason)
		}
	}()

	return call()
}
