// Package orgsim simulates a fictional company as a source of decoy records: its staff, projects, orders, invoices,
// builds, messages and more. Records refer to each other and agree on business facts and dates.
//
// This package is experimental. It stays at v0 and may change or disappear in any release.
package orgsim

import (
	"cmp"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/subkey"
)

const minSecretLength = 32

var (
	errSecret = errors.New("secret must have at least 32 bytes")
	errKind   = errors.New("unknown record kind")
	errIndex  = errors.New("record index is out of range")
)

// Config configures a Source. Only Secret is required. All replicas need the same values.
type Config struct {
	// Secret chooses the company. It can be the secret of the engine, and must stay the same when the engine rotates
	// its secret, because another value gives another company.
	Secret []byte
	// Organization changes the fictional company.
	Organization Organization
	// Scenarios adds record kinds from the .yaml, .yml and .json files in this file system.
	Scenarios fs.FS
	// Reference is the time of the newest records, such as the day of the deployment. Another value moves their dates.
	// Default 2026-01-01.
	Reference time.Time
	// Now is the clock for statuses: a pending order is fulfilled two days later. Default time.Now.
	Now func() time.Time
}

// Source implements utgard.Source. It is safe for concurrent use.
type Source struct {
	org    Organization
	kinds  map[string]kind
	counts map[string]uint64
	people directory
	seed   string

	zone        *time.Location
	holidays    map[string]bool
	events      map[string]eventOffset
	established time.Time
	opening     time.Time
	reference   time.Time
	clock       func() time.Time
}

// New validates cfg and prepares the company.
func New(cfg Config) (*Source, error) {
	if len(cfg.Secret) < minSecretLength {
		return nil, errSecret
	}

	key, err := subkey.Derive(cfg.Secret, "utgard/v1/orgsim")
	if err != nil {
		return nil, fmt.Errorf("prepare company: %w", err)
	}

	source := &Source{
		org:       cfg.Organization.clone(),
		people:    newDirectory(),
		seed:      hex.EncodeToString(key),
		events:    eventOffsets(),
		reference: cfg.Reference.UTC(),
		clock:     cfg.Now,
	}
	if cfg.Reference.IsZero() {
		source.reference = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	}

	if source.clock == nil {
		source.clock = time.Now
	}

	err = source.prepareCompany()
	if err != nil {
		return nil, fmt.Errorf("organization: %w", err)
	}

	err = source.prepareKinds(cfg.Scenarios)
	if err != nil {
		return nil, fmt.Errorf("scenarios: %w", err)
	}

	return source, nil
}

// Kinds returns the record kinds in order. Use them in utgard.Decoy.
func (s *Source) Kinds() []string {
	return slices.Sorted(maps.Keys(s.kinds))
}

// Count returns the number of records of a kind.
func (s *Source) Count(name string) (uint64, error) {
	_, known := s.kinds[name]
	if !known {
		return 0, fmt.Errorf("%q: %w", name, errKind)
	}

	return s.count(name), nil
}

// Record returns one record. Times come last.
func (s *Source) Record(name string, index uint64) (utgard.Record, error) {
	count, err := s.Count(name)
	if err != nil {
		return utgard.Record{}, err
	}

	if index >= count {
		return utgard.Record{}, fmt.Errorf("%s %d: %w", name, index, errIndex)
	}

	values := s.values(name, index, s.now())
	fields := make([]utgard.Field, 0, len(values))

	for _, field := range slices.SortedFunc(maps.Keys(values), timesLast) {
		fields = append(fields, utgard.Field{Name: field, Value: values[field]})
	}

	return utgard.Record{Fields: fields}, nil
}

func timesLast(first, second string) int {
	rank := func(name string) int {
		if strings.HasSuffix(name, "_at") {
			return 1
		}

		return 0
	}

	return cmp.Or(rank(first)-rank(second), cmp.Compare(first, second))
}

// now never precedes the reference time, so every record already exists.
func (s *Source) now() time.Time {
	now := s.clock()
	if now.Before(s.reference) {
		return s.reference
	}

	return now
}
