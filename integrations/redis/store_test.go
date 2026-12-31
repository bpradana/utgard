package redis

import (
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

	srv.FastForward(time.Minute)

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
