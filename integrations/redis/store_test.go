package redis_test

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/bpradana/utgard"
	shared "github.com/bpradana/utgard/integrations/redis"
)

var _ utgard.Store = (*shared.Store)(nil)

func TestSets(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	store := connect(t, server.Addr())

	for number := range 20 {
		size, added, err := store.Add(t.Context(), "set", strconv.Itoa(number), time.Minute)
		if err != nil || size != min(number+1, 16) || added != (number < 16) {
			t.Fatalf("member %d: size %d, added %v, %v", number, size, added, err)
		}
	}

	size, added, err := store.Add(t.Context(), "set", "3", time.Minute)
	if err != nil || size != 16 || added {
		t.Errorf("repeated member: %d, %v, %v", size, added, err)
	}
}

func TestAddRenewsTheSet(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	store := connect(t, server.Addr())

	for range 2 {
		_, _, err := store.Add(t.Context(), "set", "member", time.Minute)
		if err != nil {
			t.Fatal(err)
		}

		server.FastForward(45 * time.Second)

		if !server.Exists("utgard:set") {
			t.Fatal("the set expired too early")
		}
	}

	server.FastForward(15 * time.Second)

	if server.Exists("utgard:set") {
		t.Error("the set never expires")
	}
}

func TestValues(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)
	store := connect(t, server.Addr())

	err := store.Put(t.Context(), "key", "value", time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	value, found, err := store.Get(t.Context(), "key")
	if value != "value" || !found || err != nil {
		t.Errorf("Get = %q, %v, %v", value, found, err)
	}

	server.FastForward(time.Minute)

	value, found, err = store.Get(t.Context(), "key")
	if value != "" || found || err != nil {
		t.Errorf("Get after expiry = %q, %v, %v", value, found, err)
	}
}

func TestPrefix(t *testing.T) {
	t.Parallel()

	for prefix, want := range map[string]string{"": "utgard:", "shop:decoys:": "shop:decoys:"} {
		server := miniredis.RunT(t)
		db := redis.NewClient(&redis.Options{Addr: server.Addr()})
		store := shared.New(shared.Config{Client: db, Prefix: prefix})

		_, _, addErr := store.Add(t.Context(), "set", "member", time.Minute)
		putErr := store.Put(t.Context(), "value", "x", time.Minute)
		_, found, getErr := store.Get(t.Context(), "value")

		err := errors.Join(addErr, putErr, getErr, db.Close())
		if err != nil || !found {
			t.Fatalf("prefix %q: found %v, %v", prefix, found, err)
		}

		if got := server.Keys(); !slices.Equal(got, []string{want + "set", want + "value"}) {
			t.Errorf("prefix %q gives the keys %v", prefix, got)
		}
	}
}

func TestOneReplicaAddsAMember(t *testing.T) {
	t.Parallel()

	server := miniredis.RunT(t)

	var (
		group  sync.WaitGroup
		owners atomic.Int64
	)

	for range 16 {
		store := connect(t, server.Addr())

		group.Go(func() {
			_, added, err := store.Add(t.Context(), "set", "member", time.Minute)
			if err != nil {
				t.Error(err)
			}

			if added {
				owners.Add(1)
			}
		})
	}

	group.Wait()

	if owners.Load() != 1 {
		t.Errorf("%d replicas added the same member", owners.Load())
	}
}

// The client does not enable ContextTimeoutEnabled, so it ignores the deadline itself.
func TestStalledConnectionDeadline(t *testing.T) {
	t.Parallel()

	client, server := net.Pipe()
	defer closeChecked(t, server)

	db := redis.NewClient(&redis.Options{
		Dialer:     func(context.Context, string, string) (net.Conn, error) { return client, nil },
		MaxRetries: -1, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second,
	})
	defer closeChecked(t, db)

	begin := time.Now()
	store := shared.New(shared.Config{Client: db})

	_, _, getErr := store.Get(deadline(t), "key")
	_, _, addErr := store.Add(deadline(t), "key", "member", time.Minute)
	putErr := store.Put(deadline(t), "key", "value", time.Minute)

	for _, err := range []error{getErr, addErr, putErr} {
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("unexpected error %v", err)
		}
	}

	if spent := time.Since(begin); spent > time.Second {
		t.Errorf("three calls took %v", spent)
	}
}

func deadline(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	t.Cleanup(cancel)

	return ctx
}

func connect(t *testing.T, address string) *shared.Store {
	t.Helper()

	db := redis.NewClient(&redis.Options{Addr: address})

	t.Cleanup(func() { closeChecked(t, db) })

	return shared.New(shared.Config{Client: db})
}

func closeChecked(tb testing.TB, closer io.Closer) {
	tb.Helper()

	err := closer.Close()
	if err != nil {
		tb.Error(err)
	}
}
