package redis

import (
	"context"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestCoordination(t *testing.T) {
	srv := miniredis.RunT(t)

	c := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() { _ = c.Close() }()

	var (
		wg     sync.WaitGroup
		owners atomic.Int64
	)

	for range 16 {
		wg.Go(func() {
			n, err := (Store{c}).Add(t.Context(), "shared", 1, time.Minute)
			if err != nil {
				t.Error(err)
			}

			if n == 1 {
				owners.Add(1)
			}
		})
	}

	wg.Wait()

	if owners.Load() != 1 {
		t.Fatal("multiple owners")
	}

	srv.FastForward(45 * time.Second)

	if n, err := (Store{c}).Add(t.Context(), "shared", 1, time.Minute); err != nil || n != 17 {
		t.Fatal(n, err)
	}

	srv.FastForward(15 * time.Second)

	if srv.Exists("shared") {
		t.Fatal("key should expire")
	}
}

func TestState(t *testing.T) {
	srv := miniredis.RunT(t)

	c := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() { _ = c.Close() }()

	s := Store{c}
	if err := s.Save(t.Context(), "token", "origin", time.Hour); err != nil {
		t.Fatal(err)
	}

	if got, err := (Store{c}).Lookup(t.Context(), "token"); err != nil || got != "origin" {
		t.Fatal(got, err)
	}

	srv.FastForward(time.Hour)

	if got, err := s.Lookup(t.Context(), "token"); err != nil || got != "" {
		t.Fatal(got, err)
	}
}

func TestInvestigation(t *testing.T) {
	srv := miniredis.RunT(t)

	c := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() { _ = c.Close() }()

	s := Store{c}
	for _, v := range []string{"1", "2", "3"} {
		if _, err := s.Append(t.Context(), "a", v, 2, time.Minute); err != nil {
			t.Fatal(err)
		}
	}

	srv.FastForward(45 * time.Second)

	rows, err := (Store{c}).History(t.Context(), "a", 2)
	if err != nil || strings.Join(rows, "") != "23" {
		t.Fatal(rows, err)
	}

	srv.FastForward(15 * time.Second)

	if srv.Exists("a") {
		t.Fatal("read extended TTL")
	}
}

func TestSharedWindow(t *testing.T) {
	srv := miniredis.RunT(t)

	client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() { _ = client.Close() }()

	for _, store := range []Store{{Client: client}, {Client: client}} {
		if err := store.UpdateWindow(t.Context(), "window", time.Minute, func(old []byte) ([]byte, error) { return append(old, 'x'), nil }); err != nil {
			t.Fatal(err)
		}
	}

	srv.FastForward(50 * time.Second)

	if err := (Store{Client: client}).UpdateWindow(t.Context(), "window", time.Minute, func(old []byte) ([]byte, error) {
		if string(old) != "xx" {
			t.Fatal(string(old))
		}

		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}

	srv.FastForward(10 * time.Second)

	if srv.Exists("window") {
		t.Fatal("read extended the window")
	}
}

func TestReferences(t *testing.T) {
	srv := miniredis.RunT(t)

	c := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() { _ = c.Close() }()

	for _, key := range []string{"link", "token", "entry"} {
		for _, value := range []string{"first", "other"} {
			got, err := (Store{c}).LoadOrStore(t.Context(), key, value, time.Minute)
			if err != nil || got != "first" {
				t.Fatal(got, err)
			}
		}

		srv.FastForward(time.Minute)

		if srv.Exists(key) {
			t.Fatal(key)
		}
	}
}

func TestStalledConnectionDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = server.Close() }()

	c := redis.NewClient(&redis.Options{
		Dialer:                func(context.Context, string, string) (net.Conn, error) { return client, nil },
		ContextTimeoutEnabled: true, MaxRetries: -1, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second,
	})
	defer func() { _ = c.Close() }()

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()

	_, err := (Store{c}).Lookup(ctx, "key")
	if err == nil || time.Since(start) > time.Second {
		t.Fatal("stalled Redis did not honor deadline", err)
	}
}
