// Package builtin generates a small set of fictional users, services, settings and audit events.
//
// Every name is built from syllables chosen by the secret, so two deployments do not share text. Email and service
// hosts end in .internal, which is reserved for private networks and never belongs to a real company.
package builtin

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/bpradana/utgard/internal/record"
	"github.com/bpradana/utgard/internal/subkey"
)

const (
	users       = "users"
	services    = "services"
	settings    = "settings"
	auditEvents = "audit_events"

	info = "utgard/v1/builtin"
	day  = 24 * time.Hour
)

var (
	errKind  = errors.New("unknown record kind")
	errIndex = errors.New("record index is out of range")
)

// Source generates records from a secret. It holds no state and is safe for concurrent use.
type Source struct {
	key    []byte
	domain string
	start  time.Time
	counts map[string]uint64
}

// New returns the source for a secret. The same secret always gives the same records.
func New(secret []byte) (*Source, error) {
	key, err := subkey.Derive(secret, info)
	if err != nil {
		return nil, fmt.Errorf("builtin source: %w", err)
	}

	source := &Source{key: key}
	random := source.random("deployment", 0)
	source.domain = word(random) + ".internal"
	source.start = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(upTo(random, 200*day)).Truncate(time.Second)
	source.counts = map[string]uint64{
		users:       120 + random.Uint64N(120),
		services:    12 + random.Uint64N(16),
		settings:    8 + random.Uint64N(12),
		auditEvents: 3000 + random.Uint64N(2000),
	}

	return source, nil
}

// Kinds returns the record kinds this package supplies.
func Kinds() []string {
	return []string{users, services, settings, auditEvents}
}

// Count returns the number of records of a kind.
func (s *Source) Count(kind string) (uint64, error) {
	count, ok := s.counts[kind]
	if !ok {
		return 0, fmt.Errorf("%q: %w", kind, errKind)
	}

	return count, nil
}

// Record returns one record. Records are ordered from oldest to newest.
func (s *Source) Record(kind string, index uint64) (record.Record, error) {
	count, err := s.Count(kind)
	if err != nil {
		return record.Record{}, err
	}

	if index >= count {
		return record.Record{}, fmt.Errorf("%s %d: %w", kind, index, errIndex)
	}

	random := s.random(kind, index)

	switch kind {
	case users:
		return s.user(random, index), nil
	case services:
		return s.service(random, index), nil
	case settings:
		return s.setting(random, index), nil
	default:
		return s.auditEvent(random, index), nil
	}
}

func (s *Source) user(random *rand.Rand, index uint64) record.Record {
	first, last := word(random), word(random)

	return record.Record{Fields: []record.Field{
		{Name: "name", Value: title(first) + " " + title(last)},
		{Name: "email", Value: first + "." + last + "@" + s.domain},
		{Name: "admin", Value: random.IntN(12) == 0},
		{Name: "active", Value: random.IntN(10) != 0},
		{Name: "created_at", Value: s.at(random, index, 2*day)},
	}}
}

func (s *Source) service(random *rand.Rand, index uint64) record.Record {
	name := word(random) + "-" + word(random)

	return record.Record{Fields: []record.Field{
		{Name: "name", Value: name},
		{Name: "url", Value: "https://" + name + "." + s.domain},
		{Name: "owner_id", Value: s.pick(random, users)},
		{Name: "enabled", Value: random.IntN(8) != 0},
		{Name: "created_at", Value: s.at(random, index, 20*day)},
	}}
}

func (s *Source) setting(random *rand.Rand, index uint64) record.Record {
	return record.Record{Fields: []record.Field{
		{Name: "name", Value: word(random) + "_" + word(random)},
		{Name: "service_id", Value: s.pick(random, services)},
		{Name: "enabled", Value: random.IntN(4) != 0},
		{Name: "timeout_seconds", Value: 5 * (1 + random.IntN(24))},
		{Name: "updated_by", Value: s.pick(random, users)},
		{Name: "updated_at", Value: s.at(random, index, 25*day)},
	}}
}

func (s *Source) auditEvent(random *rand.Rand, index uint64) record.Record {
	address := fmt.Sprintf("10.%d.%d.%d", random.IntN(256), random.IntN(256), 1+random.IntN(254))

	return record.Record{Fields: []record.Field{
		{Name: "actor_id", Value: s.pick(random, users)},
		{Name: "service_id", Value: s.pick(random, services)},
		{Name: "address", Value: address},
		{Name: "allowed", Value: random.IntN(15) != 0},
		{Name: "created_at", Value: s.at(random, index, 3*time.Hour)},
	}}
}

func (s *Source) pick(random *rand.Rand, kind string) record.Ref {
	return record.Ref{Kind: kind, Index: random.Uint64N(s.counts[kind])}
}

// at places a record in its own slot, so times rise with the index.
func (s *Source) at(random *rand.Rand, index uint64, slot time.Duration) time.Time {
	offset := time.Duration(index) * slot //nolint:gosec // The index is below the count, at most 5,000.

	return s.start.Add(offset + upTo(random, slot)).Truncate(time.Second)
}

func (s *Source) random(kind string, index uint64) *rand.Rand {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(binary.BigEndian.AppendUint64(nil, index))
	mac.Write([]byte(kind))

	return rand.New(rand.NewChaCha8([32]byte(mac.Sum(nil)))) //nolint:gosec // Fictional data, seeded with a secret.
}

func upTo(random *rand.Rand, limit time.Duration) time.Duration {
	return time.Duration(random.Int64N(int64(limit)))
}
