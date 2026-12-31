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
