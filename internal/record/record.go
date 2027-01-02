// Package record holds the record types shared by the engine and its sources. The engine exports them as aliases,
// because builtin cannot import the engine that uses it by default.
package record

// Record is one fictional object. Fields keep their order in the response.
type Record struct {
	Fields []Field
}

// Field is one named value: a string, integer, float, bool, nil, time.Time, Ref or []any of these.
type Field struct {
	Name  string
	Value any
}

// Ref points to another record. The engine writes it as that record's ID.
type Ref struct {
	Kind  string
	Index uint64
}

// Source supplies the records of each kind. Implementations must be safe for concurrent use, and must return the
// same record for the same kind and index on every replica.
type Source interface {
	// Count returns the number of records of a kind, or an error for an unknown kind.
	Count(kind string) (uint64, error)
	// Record returns the record at an index below Count.
	Record(kind string, index uint64) (Record, error)
}
