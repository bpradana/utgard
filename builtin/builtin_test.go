package builtin_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/builtin"
)

func TestSourceImplementsInterface(t *testing.T) {
	t.Parallel()

	var _ utgard.Source = newSource(t, "a")
}

func TestRecordsAreStable(t *testing.T) {
	t.Parallel()

	first, second, other := newSource(t, "a"), newSource(t, "a"), newSource(t, "b")

	for _, kind := range builtin.Kinds() {
		got, want := read(t, first, kind, 3), read(t, second, kind, 3)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: same secret gave %v and %v", kind, got, want)
		}

		if reflect.DeepEqual(got, read(t, other, kind, 3)) {
			t.Errorf("%s: different secrets gave the same record", kind)
		}

		if reflect.DeepEqual(got, read(t, first, kind, 4)) {
			t.Errorf("%s: different indexes gave the same record", kind)
		}
	}
}

func TestReferencesResolve(t *testing.T) {
	t.Parallel()

	source := newSource(t, "a")

	eachField(t, source, func(_ string, field utgard.Field) {
		ref, ok := field.Value.(utgard.Ref)
		if ok {
			read(t, source, ref.Kind, ref.Index)
		}
	})
}

func TestTimesArePast(t *testing.T) {
	t.Parallel()

	limit := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

	for _, secret := range []string{"a", "b", "c", "d"} {
		eachField(t, newSource(t, secret), func(kind string, field utgard.Field) {
			at, ok := field.Value.(time.Time)
			if ok && !at.Before(limit) {
				t.Errorf("secret %s, %s.%s is %v", secret, kind, field.Name, at)
			}
		})
	}
}

func TestOutOfRange(t *testing.T) {
	t.Parallel()

	source := newSource(t, "a")

	_, err := source.Record("users", count(t, source, "users"))
	if err == nil {
		t.Error("index beyond the count was accepted")
	}

	_, err = source.Record("invoices", 0)
	if err == nil {
		t.Error("record of an unknown kind was returned")
	}

	_, err = source.Count("invoices")
	if err == nil {
		t.Error("unknown kind was counted")
	}
}

// A string that every deployment returns would identify Utgard.
func TestNoStringIsSharedAcrossSecrets(t *testing.T) {
	t.Parallel()

	seen := map[string]int{}

	const secrets = 100
	for i := range secrets {
		for value := range texts(t, newSource(t, string(rune('A'+i)))) {
			seen[value]++
		}
	}

	for value, uses := range seen {
		if uses > secrets/10 {
			t.Errorf("%q appears with %d of %d secrets", value, uses, secrets)
		}
	}
}

func texts(t *testing.T, source *builtin.Source) map[string]bool {
	t.Helper()

	result := map[string]bool{}

	eachField(t, source, func(_ string, field utgard.Field) {
		text, ok := field.Value.(string)
		if ok {
			result[text] = true
		}
	})

	return result
}

func eachField(t *testing.T, source *builtin.Source, visit func(kind string, field utgard.Field)) {
	t.Helper()

	for _, kind := range builtin.Kinds() {
		for index := range count(t, source, kind) {
			for _, field := range read(t, source, kind, index).Fields {
				visit(kind, field)
			}
		}
	}
}

func newSource(t *testing.T, seed string) *builtin.Source {
	t.Helper()

	source, err := builtin.New([]byte(strings.Repeat(seed, 32)))
	if err != nil {
		t.Fatal(err)
	}

	return source
}

func count(t *testing.T, source *builtin.Source, kind string) uint64 {
	t.Helper()

	total, err := source.Count(kind)
	if err != nil || total == 0 {
		t.Fatalf("Count(%q) = %d, %v", kind, total, err)
	}

	return total
}

func read(t *testing.T, source *builtin.Source, kind string, index uint64) utgard.Record {
	t.Helper()

	record, err := source.Record(kind, index)
	if err != nil || len(record.Fields) == 0 {
		t.Fatalf("Record(%q, %d) = %v, %v", kind, index, record, err)
	}

	return record
}
