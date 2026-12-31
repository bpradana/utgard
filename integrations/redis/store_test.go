package redis_test

import (
	"context"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	subject "github.com/bpradana/utgard/integrations/redis"
	"github.com/redis/go-redis/v9"
)

func TestCoordination(t *testing.T) {
	t.Parallel()
	srv := miniredis.RunT(t)

	db := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer closeChecked(t, db)

	var (
		wg     sync.WaitGroup
		owners atomic.Int64
	)

	for range 16 {
		wg.Go(func() {
			n, err := (subject.Store{Client: db}).Add(t.Context(), "shared", 1, time.Minute)
			if err != nil {
				t.Error(err)
			}

			recordOwner(n, &owners)
		})
	}

	wg.Wait()

	if owners.Load() != 1 {
		t.Fatal("multiple owners")
	}

	srv.FastForward(45 * time.Second)

	n, err := (subject.Store{Client: db}).Add(t.Context(), "shared", 1, time.Minute)
	if err != nil || n != 17 {
		t.Fatal(n, err)
	}

	srv.FastForward(15 * time.Second)

	if srv.Exists("shared") {
		t.Fatal("key should expire")
	}
}

func TestState(t *testing.T) {
	t.Parallel()
	srv := miniredis.RunT(t)

	db := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer closeChecked(t, db)

	store := subject.Store{Client: db}

	err := store.Save(t.Context(), "token", "origin", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	got, err := (subject.Store{Client: db}).Lookup(t.Context(), "token")
	if err != nil || got != "origin" {
		t.Fatal(got, err)
	}

	srv.FastForward(time.Hour)

	got, err = store.Lookup(t.Context(), "token")
	if err != nil || got != "" {
		t.Fatal(got, err)
	}
}

func TestInvestigation(t *testing.T) {
	t.Parallel()
	srv := miniredis.RunT(t)

	db := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer closeChecked(t, db)

	store := subject.Store{Client: db}
	for _, v := range []string{"1", "2", "3"} {
		_, err := store.Append(t.Context(), "a", v, 2, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
	}

	srv.FastForward(45 * time.Second)

	rows, err := (subject.Store{Client: db}).History(t.Context(), "a", 2)
	if err != nil || strings.Join(rows, "") != "23" {
		t.Fatal(rows, err)
	}

	srv.FastForward(15 * time.Second)

	if srv.Exists("a") {
		t.Fatal("read extended TTL")
	}
}

func TestSharedWindow(t *testing.T) {
	t.Parallel()
	srv := miniredis.RunT(t)

	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer closeChecked(t, client)

	for _, store := range []subject.Store{{Client: client}, {Client: client}} {
		err := store.UpdateWindow(t.Context(), "window", time.Minute, func(old []byte) ([]byte, error) {
			return append(old, 'x'), nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	srv.FastForward(50 * time.Second)

	store := subject.Store{Client: client}

	err := store.UpdateWindow(t.Context(), "window", time.Minute, func(old []byte) ([]byte, error) {
		if string(old) != "xx" {
			t.Fatal(string(old))
		}

		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	srv.FastForward(10 * time.Second)

	if srv.Exists("window") {
		t.Fatal("read extended the window")
	}
}

func TestReferences(t *testing.T) {
	t.Parallel()
	srv := miniredis.RunT(t)

	db := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer closeChecked(t, db)

	for _, key := range []string{"link", "token", "entry"} {
		checkReference(t, db, key)
		srv.FastForward(time.Minute)

		if srv.Exists(key) {
			t.Fatal(key)
		}
	}
}

func TestStalledConnectionDeadline(t *testing.T) {
	t.Parallel()

	client, server := net.Pipe()
	defer closeChecked(t, server)

	db := redis.NewClient(&redis.Options{
		Dialer:                func(context.Context, string, string) (net.Conn, error) { return client, nil },
		ContextTimeoutEnabled: true, MaxRetries: -1, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second,
	})
	defer closeChecked(t, db)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()

	_, err := (subject.Store{Client: db}).Lookup(ctx, "key")
	if err == nil || time.Since(start) > time.Second {
		t.Fatal("stalled Redis did not honor deadline", err)
	}
}

func closeChecked(tb testing.TB, closer io.Closer) {
	tb.Helper()

	err := closer.Close()
	if err != nil {
		tb.Error(err)
	}
}

func recordOwner(n int64, owners *atomic.Int64) {
	if n == 1 {
		owners.Add(1)
	}
}

func checkReference(t *testing.T, db *redis.Client, key string) {
	t.Helper()

	for _, value := range []string{"first", "other"} {
		got, err := (subject.Store{Client: db}).LoadOrStore(t.Context(), key, value, time.Minute)
		if err != nil || got != "first" {
			t.Fatal(got, err)
		}
	}
}
