// Package redis coordinates Utgard counters across replicas.
package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store uses one expiring Redis key per counter.
type Store struct{ Client redis.Scripter }

var increment = redis.NewScript(`
if tonumber(ARGV[1]) == 0 then return tonumber(redis.call('GET',KEYS[1]) or '0') end
local n=redis.call('INCRBY',KEYS[1],ARGV[1])
if n==tonumber(ARGV[1]) then redis.call('PEXPIRE',KEYS[1],ARGV[2]) end
return n`)

// Add increments without extending an existing cooldown.
func (s Store) Add(ctx context.Context, key string, n int64, ttl time.Duration) (int64, error) {
	return increment.Run(ctx, s.Client, []string{key}, n, max(1, ttl.Milliseconds())).Int64()
}

var (
	readState  = redis.NewScript("return redis.call('GET',KEYS[1]) or ''")
	writeState = redis.NewScript("return redis.call('SET',KEYS[1],ARGV[1],'PX',ARGV[2])")
)

// Lookup reads an unexpired decision or token origin.
func (s Store) Lookup(ctx context.Context, key string) (string, error) {
	return readState.Run(ctx, s.Client, []string{key}).Text()
}

// Save records an expiring decision or token origin.
func (s Store) Save(ctx context.Context, key, value string, ttl time.Duration) error {
	return writeState.Run(ctx, s.Client, []string{key}, value, max(1, ttl.Milliseconds())).Err()
}
