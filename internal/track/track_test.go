package track_test

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard/internal/track"
)

func TestLRUEvictsTheOldestEntry(t *testing.T) {
	t.Parallel()

	entries := track.NewLRU[int](2)
	entries.Put("a", 1)
	entries.Put("b", 2)
	entries.Get("a")
	entries.Put("c", 3)

	_, kept := entries.Get("a")
	_, evicted := entries.Get("b")

	if !kept || evicted || entries.Len() != 2 {
		t.Fatalf("a kept: %v, b still there: %v, length %d", kept, evicted, entries.Len())
	}
}

func TestMemorySets(t *testing.T) {
	t.Parallel()

	store := track.NewMemory(10)

	for _, tc := range []struct {
		member string
		size   int
		added  bool
	}{{"x", 1, true}, {"y", 2, true}, {"x", 2, false}} {
		size, added := add(t, store, "set", tc.member)
		if size != tc.size || added != tc.added {
			t.Errorf("Add(%s) = %d, %v", tc.member, size, added)
		}
	}
}

func TestMemorySetsExpire(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := track.NewMemory(10)

		for _, tc := range []struct {
			pause  time.Duration
			member string
			size   int
		}{{0, "x", 1}, {59 * time.Minute, "x", 1}, {59 * time.Minute, "y", 2}, {time.Hour, "z", 1}} {
			time.Sleep(tc.pause)

			if size, _ := add(t, store, "set", tc.member); size != tc.size {
				t.Errorf("after %v the set has %d members, want %d", tc.pause, size, tc.size)
			}
		}
	})
}

func TestMemorySetsAreSmall(t *testing.T) {
	t.Parallel()

	store := track.NewMemory(10)
	for i := range track.MaxMembers {
		add(t, store, "set", strconv.Itoa(i))
	}

	size, added := add(t, store, "set", "one more")
	if size != track.MaxMembers || added {
		t.Fatalf("a full set returned %d, %v", size, added)
	}
}

func TestMemoryValues(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		store := track.NewMemory(10)

		err := store.Put(t.Context(), "key", "value", time.Hour)
		if err != nil {
			t.Fatal(err)
		}

		value, found, err := store.Get(t.Context(), "key")
		if !found || err != nil || value != "value" {
			t.Errorf("Get = %q, %v", value, found)
		}

		time.Sleep(time.Hour)

		value, found, err = store.Get(t.Context(), "key")
		if found || err != nil {
			t.Errorf("an expired value %q was returned", value)
		}
	})
}

func TestMillionClientsStayWithinTheLimit(t *testing.T) {
	t.Parallel()

	const limit = 4096

	store := track.NewMemory(limit)
	for i := range 1_000_000 {
		add(t, store, strconv.Itoa(i), "x")
	}

	if store.Len() != limit {
		t.Fatalf("%d entries, want %d", store.Len(), limit)
	}
}

func BenchmarkAddWithEviction(b *testing.B) {
	for _, limit := range []int{1_000, 100_000} {
		b.Run(strconv.Itoa(limit), func(b *testing.B) {
			store := track.NewMemory(limit)
			for i := range limit {
				add(b, store, "old"+strconv.Itoa(i), "x")
			}

			number := 0

			for b.Loop() {
				add(b, store, strconv.Itoa(number), "x")
				number++
			}
		})
	}
}

func add(tb testing.TB, store *track.Memory, set, member string) (int, bool) {
	tb.Helper()

	size, added, err := store.Add(context.Background(), set, member, time.Hour)
	if err != nil {
		tb.Fatal(err)
	}

	return size, added
}
