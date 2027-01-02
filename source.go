package utgard

import "github.com/bpradana/utgard/internal/record"

// Source supplies fictional records. See the builtin package for the default.
type Source = record.Source

// Record is one fictional object with ordered fields. The engine adds the id field.
type Record = record.Record

// Field is one named value: a string, integer, float, bool, nil, time.Time, Ref or []any of these.
type Field = record.Field

// Ref points to another record. The engine writes it as that record's encrypted ID.
type Ref = record.Ref
