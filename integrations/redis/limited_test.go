package redis

import (
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestLimitedBurst(t *testing.T) {
	server := miniredis.RunT(t)

	c := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer func() { _ = c.Close() }()

	store := Store{c}
	record := `{"Kind":"rate_limited","Method":"GET","BudgetReason":"rate","Timestamp":"2026-01-01T00:00:01Z","Offered":null,"Extra":{"Value":9007199254740993}}`

	if _, err := store.Append(t.Context(), "k", `{"Kind":"discovery"}`, 2, time.Minute); err != nil {
		t.Fatal(err)
	}

	for range 5 {
		if _, err := store.AppendLimited(t.Context(), "k", record, 2, time.Minute); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := store.History(t.Context(), "k", 2)
	if err != nil || len(rows) != 2 || !strings.Contains(rows[0], "discovery") || !strings.Contains(rows[1], `"Count":5`) || !strings.Contains(rows[1], `"Extra":{"Value":9007199254740993}`) {
		t.Fatal(rows, err)
	}
}

func BenchmarkLimitedBurst(b *testing.B) {
	server := miniredis.RunT(b)
	c := redis.NewClient(&redis.Options{Addr: server.Addr()})

	defer func() { _ = c.Close() }()

	store := Store{c}
	record := `{"Kind":"rate_limited","Method":"GET","Status":429,"BudgetReason":"rate","Timestamp":"2026-01-01T00:00:01Z"}`

	for range 63 {
		if _, err := store.Append(b.Context(), "k", `{"Kind":"discovery"}`, 64, time.Minute); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()

	for b.Loop() {
		rows, err := store.AppendLimited(b.Context(), "k", record, 64, time.Minute)
		if err != nil || len(rows) != 64 {
			b.Fatal(rows, err)
		}
	}
}
