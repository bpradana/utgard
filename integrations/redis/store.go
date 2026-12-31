// Package redis coordinates Utgard counters, responses and history across replicas.
package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Store uses the host's existing go-redis client.
type Store struct {
	Client redis.UniversalClient
}

// Add starts a fixed cooldown only on the first increment.
func (s Store) Add(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	if delta == 0 {
		v, err := s.Client.Get(ctx, key).Int64()
		if errors.Is(err, redis.Nil) {
			return 0, nil
		}

		return v, wrap(err)
	}

	var count *redis.IntCmd

	_, err := s.Client.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.SetNX(ctx, key, 0, ttl)
		count = tx.IncrBy(ctx, key, delta)

		return nil
	})
	if err != nil {
		return 0, wrap(err)
	}

	value, err := count.Result()

	return value, wrap(err)
}

// Lookup reads an unexpired decision or token origin.
func (s Store) Lookup(ctx context.Context, key string) (string, error) {
	value, err := s.Client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}

	return value, wrap(err)
}

// Save records an expiring decision or token origin.
func (s Store) Save(ctx context.Context, key, value string, ttl time.Duration) error {
	if ttl <= 0 {
		return storeError("positive TTL required")
	}

	return wrap(s.Client.Set(ctx, key, value, ttl).Err())
}

// Append adds a record and returns a bounded snapshot in insertion order.
// A single transaction keeps concurrent callers from interleaving their updates.
func (s Store) Append(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error) {
	if limit < 1 || ttl <= 0 {
		return nil, storeError("positive history limit and TTL required")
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
		return nil, wrap(err)
	}

	return historyResult(rows.Result())
}

// History reads the newest records without extending their lifetime.
func (s Store) History(ctx context.Context, key string, limit int) ([]string, error) {
	return historyResult(s.Client.LRange(ctx, key, -int64(limit), -1).Result())
}

// UpdateWindow retries a conflicting update without holding a Redis lock.
func (s Store) UpdateWindow(ctx context.Context, key string, ttl time.Duration,
	update func([]byte) ([]byte, error),
) error {
	for range 4 {
		err := s.Client.Watch(ctx, func(tx *redis.Tx) error {
			return updateSnapshot(ctx, tx, key, ttl, update)
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return wrap(err)
		}
	}

	return redis.TxFailedErr
}

// LoadOrStore returns the first unexpired credential origin or encrypted reference.
func (s Store) LoadOrStore(ctx context.Context, key, value string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		return "", storeError("positive TTL required")
	}

	for range 2 {
		created, err := s.Client.SetNX(ctx, key, value, ttl).Result()
		if err != nil {
			return "", wrap(err)
		}

		if created {
			return value, nil
		}

		stored, err := s.Client.Get(ctx, key).Result()
		if !errors.Is(err, redis.Nil) {
			return stored, wrap(err)
		}
	}

	return "", storeError("reference expired during lookup")
}

// AppendLimited rolls up adjacent denials without evicting a navigation record
// for every request in a burst. Keep the history and its expiry atomic.
func (s Store) AppendLimited(ctx context.Context, key, record string, limit int, ttl time.Duration) ([]string, error) {
	if limit < 1 || ttl <= 0 {
		return nil, storeError("positive history limit and TTL required")
	}

	var next denial

	err := json.Unmarshal([]byte(record), &next)
	if err != nil {
		return nil, wrap(err)
	}

	batch := denialBatch{key, record, next, limit, ttl}

	for range 4 {
		var rows *redis.StringSliceCmd

		err = s.Client.Watch(ctx, func(tx *redis.Tx) error {
			var updateErr error

			rows, updateErr = batch.update(ctx, tx)

			return updateErr
		}, key)
		if err == nil {
			return historyResult(rows.Result())
		}

		if !errors.Is(err, redis.TxFailedErr) {
			return nil, wrap(err)
		}
	}

	return nil, redis.TxFailedErr
}

type denialBatch struct {
	key    string
	record string
	next   denial
	limit  int
	ttl    time.Duration
}

func (batch denialBatch) update(ctx context.Context, tx *redis.Tx) (*redis.StringSliceCmd, error) {
	last, err := tx.LIndex(ctx, batch.key, -1).Bytes()
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, wrap(err)
	}

	replacement, err := batch.next.combine(last)
	if err != nil {
		return nil, err
	}

	var rows *redis.StringSliceCmd

	_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		if replacement != nil {
			pipe.LSet(ctx, batch.key, -1, replacement)
		} else {
			pipe.RPush(ctx, batch.key, batch.record)
		}

		pipe.LTrim(ctx, batch.key, -int64(batch.limit), -1)
		pipe.PExpire(ctx, batch.key, batch.ttl)
		rows = pipe.LRange(ctx, batch.key, 0, -1)

		return nil
	})

	return rows, wrap(err)
}

func (next denial) combine(last []byte) ([]byte, error) {
	var previous denial
	// Unrelated rows in the history must remain untouched.
	decoded := json.Unmarshal(last, &previous) == nil
	if !decoded || !next.matches(previous) {
		return nil, nil
	}

	var fields map[string]json.RawMessage

	err := json.Unmarshal(last, &fields)
	if err != nil {
		return nil, wrap(err)
	}

	fields["Count"] = strconv.AppendInt(nil, int64(max(1, previous.Count))+1, 10)
	data, err := json.Marshal(fields)

	return data, wrap(err)
}

func (next denial) matches(previous denial) bool {
	return previous.Kind == "rate_limited" && next.Kind == "rate_limited" && previous.Method == next.Method &&
		previous.BudgetReason == next.BudgetReason && previous.Timestamp.Unix() == next.Timestamp.Unix()
}

type denial struct {
	Timestamp    time.Time `json:"Timestamp"`
	Kind         string    `json:"Kind"`
	Method       string    `json:"Method"`
	BudgetReason string    `json:"BudgetReason"`
	Count        int       `json:"Count"`
}

type storeError string

func (message storeError) Error() string { return string(message) }

func historyResult(value []string, err error) ([]string, error) { return value, wrap(err) }
func wrap(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("utgard redis: %w", err)
}

func updateSnapshot(ctx context.Context, tx *redis.Tx, key string, ttl time.Duration,
	update func([]byte) ([]byte, error),
) error {
	data, err := tx.Get(ctx, key).Bytes()
	if err != nil && !errors.Is(err, redis.Nil) {
		return wrap(err)
	}

	next, err := update(data)
	if err != nil || next == nil {
		return wrap(err)
	}

	_, err = tx.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Set(ctx, key, next, ttl)

		return nil
	})

	return wrap(err)
}
