// Package redis coordinates Utgard counters, responses and history across replicas.
package redis

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store uses the host's existing go-redis client.
type Store struct {
	Client redis.UniversalClient
}

// Add starts a fixed cooldown only on the first increment.
func (s Store) Add(ctx context.Context, key string, n int64, ttl time.Duration) (int64, error) {
	if n == 0 {
		v, err := s.Client.Get(ctx, key).Int64()
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}

		return v, err
	}

	var count *redis.IntCmd

	_, err := s.Client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.SetNX(ctx, key, 0, ttl)
		count = tx.IncrBy(ctx, key, n)

		return nil
	})
	if err != nil {
		return 0, err
	}

	return count.Result()
}

// Lookup reads an unexpired decision or token origin.
func (s Store) Lookup(ctx context.Context, key string) (string, error) {
	value, err := s.Client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}

	return value, err
}

// Save records an expiring decision or token origin.
func (s Store) Save(ctx context.Context, key, value string, ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("positive TTL required")
	}

	return s.Client.Set(ctx, key, value, ttl).Err()
}

// Append adds a record and returns a bounded snapshot in insertion order.
// A single transaction keeps concurrent callers from interleaving their updates.
func (s Store) Append(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error) {
	if limit < 1 || ttl <= 0 {
		return nil, errors.New("positive history limit and TTL required")
	}

	var rows *redis.StringSliceCmd

	_, err := s.Client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.RPush(ctx, key, record)
		tx.LTrim(ctx, key, -int64(limit), -1)
		tx.PExpire(ctx, key, ttl)
		rows = tx.LRange(ctx, key, 0, -1)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return rows.Result()
}

// History reads the newest records without extending their lifetime.
func (s Store) History(ctx context.Context, key string, limit int) ([]string, error) {
	return s.Client.LRange(ctx, key, -int64(limit), -1).Result()
}

// UpdateWindow retries a conflicting update without holding a Redis lock.
func (s Store) UpdateWindow(ctx context.Context, key string, ttl time.Duration, update func([]byte) ([]byte, error)) error {
	for range 4 {
		err := s.Client.Watch(ctx, func(tx *redis.Tx) error {
			data, err := tx.Get(ctx, key).Bytes()
			if err != nil && !errors.Is(err, redis.Nil) {
				return err
			}

			next, err := update(data)
			if err != nil || next == nil {
				return err
			}

			_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error { p.Set(ctx, key, next, ttl); return nil })

			return err
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}

	return redis.TxFailedErr
}

// LoadOrStore returns the first unexpired credential origin or encrypted reference.
func (s Store) LoadOrStore(ctx context.Context, key, value string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		return "", errors.New("positive TTL required")
	}

	for range 2 {
		created, err := s.Client.SetNX(ctx, key, value, ttl).Result()
		if err != nil {
			return "", err
		}

		if created {
			return value, nil
		}

		stored, err := s.Client.Get(ctx, key).Result()
		if !errors.Is(err, redis.Nil) {
			return stored, err
		}
	}

	return "", errors.New("reference expired during lookup")
}

// AppendLimited rolls up adjacent denials without evicting a navigation record
// for every request in a burst. Keep the history and its expiry atomic.
func (s Store) AppendLimited(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error) {
	if limit < 1 || ttl <= 0 {
		return nil, errors.New("positive history limit and TTL required")
	}

	var next denial
	if err := json.Unmarshal([]byte(record), &next); err != nil {
		return nil, err
	}

	for range 4 {
		var rows *redis.StringSliceCmd

		err := s.Client.Watch(ctx, func(tx *redis.Tx) error {
			last, err := tx.LIndex(ctx, key, -1).Bytes()
			if err != nil && !errors.Is(err, redis.Nil) {
				return err
			}

			var previous denial

			merge := len(last) != 0 && json.Unmarshal(last, &previous) == nil &&
				previous.Kind == "rate_limited" && previous.Method == next.Method &&
				previous.BudgetReason == next.BudgetReason && previous.Timestamp.Unix() == next.Timestamp.Unix()

			_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
				if merge {
					var fields map[string]json.RawMessage
					if err := json.Unmarshal(last, &fields); err != nil {
						return err
					}

					fields["Count"] = strconv.AppendInt(nil, int64(max(1, previous.Count))+1, 10)

					data, err := json.Marshal(fields)
					if err != nil {
						return err
					}

					p.LSet(ctx, key, -1, data)
				} else {
					p.RPush(ctx, key, record)
				}

				p.LTrim(ctx, key, -int64(limit), -1)
				p.PExpire(ctx, key, ttl)
				rows = p.LRange(ctx, key, 0, -1)

				return nil
			})

			return err
		}, key)
		if err == nil {
			return rows.Result()
		}

		if !errors.Is(err, redis.TxFailedErr) {
			return nil, err
		}
	}

	return nil, redis.TxFailedErr
}

type denial struct {
	Timestamp    time.Time
	Kind         string
	Method       string
	BudgetReason string
	Count        int
}
