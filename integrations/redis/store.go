// Package redis shares Utgard tracking and decisions between replicas.
package redis

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	defaultPrefix = "utgard:"
	// maxMembers is the set size that utgard.Store allows. A visitor must not be able to fill Redis.
	maxMembers = 16
)

var errReply = errors.New("unexpected reply")

// addMember returns the size of the set and 1 when the member is new. It is one script, so two replicas that add the
// same member at the same time never both see it as new.
//
//nolint:gochecknoglobals // A constant script with its hash.
var addMember = redis.NewScript(`
local size = redis.call('SCARD', KEYS[1])
local added = 0
if size < tonumber(ARGV[3]) then
	added = redis.call('SADD', KEYS[1], ARGV[1])
end
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return {size + added, added}
`)

// Config configures a Store. Client is required.
type Config struct {
	// Client is an existing client. The application owns it and closes it after the engine.
	Client redis.UniversalClient
	// Prefix starts every key. Replicas share data only when they use the same prefix. Default "utgard:".
	Prefix string
}

// Store is a utgard.Store.
type Store struct {
	client redis.UniversalClient
	prefix string
}

// New returns a store that uses cfg.Client.
func New(cfg Config) *Store {
	return &Store{client: cfg.Client, prefix: cmp.Or(cfg.Prefix, defaultPrefix)}
}

// Add puts member in a set and renews the set.
func (s *Store) Add(ctx context.Context, set, member string, ttl time.Duration) (int, bool, error) {
	reply, err := within(ctx, func() ([]int64, error) {
		return addMember.Run(ctx, s.client, []string{s.prefix + set}, member, ttl.Milliseconds(), maxMembers).Int64Slice()
	})
	if err != nil {
		return 0, false, err
	}

	if len(reply) != 2 { //nolint:mnd // Size and added.
		return 0, false, errReply
	}

	return int(reply[0]), reply[1] == 1, nil
}

// Put sets a value.
func (s *Store) Put(ctx context.Context, key, value string, ttl time.Duration) error {
	_, err := within(ctx, func() (string, error) {
		return s.client.Set(ctx, s.prefix+key, value, ttl).Result()
	})

	return err
}

// Get returns a value that has not expired.
func (s *Store) Get(ctx context.Context, key string) (string, bool, error) {
	value, err := within(ctx, func() (string, error) { return s.client.Get(ctx, s.prefix+key).Result() })
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}

	return value, err == nil, err
}

// within returns when ctx ends, even if the client ignores deadlines. That is the default of go-redis. The abandoned
// call ends at the client's own timeout, and the engine waits before it tries again, so few calls can wait at once.
func within[T any](ctx context.Context, call func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}

	done := make(chan result, 1)

	go func() {
		value, err := call()
		done <- result{value, err}
	}()

	select {
	case <-ctx.Done():
		var zero T

		return zero, fmt.Errorf("redis: %w", ctx.Err())
	case reply := <-done:
		if reply.err != nil {
			return reply.value, fmt.Errorf("redis: %w", reply.err)
		}

		return reply.value, nil
	}
}
