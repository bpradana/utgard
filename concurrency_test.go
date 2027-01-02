package utgard_test

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/track"
)

// TestConcurrentRequests is most useful with the race detector. Real requests must each reach the host once.
func TestConcurrentRequests(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		requestConcurrently(t)
	})
}

func requestConcurrently(t *testing.T) {
	t.Helper()

	const workers, rounds = 8, 50

	log := &eventLog{}
	cfg := decideConfig(utgard.Throttle)
	cfg.Observer = log
	cfg.Store = track.NewMemory(1000)
	engine := newEngine(t, cfg)

	var (
		served atomic.Int64
		group  sync.WaitGroup
	)

	handler := engine.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served.Add(1) }))
	key := leakedKey(t, handler)

	for worker := range workers {
		group.Go(func() {
			name := strconv.Itoa(worker)

			for range rounds {
				do(handler, http.MethodGet, usersPath, as(name, ""))
				do(handler, http.MethodGet, servicesPath, as(name+" with key", key))
				do(handler, http.MethodGet, realPath, as(name, ""))
			}
		})
	}

	group.Wait()

	err := engine.Close(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if served.Load() != workers*rounds {
		t.Errorf("the host served %d requests, want %d", served.Load(), workers*rounds)
	}

	if shared := log.with(utgard.SignalKeyShared); len(shared) != workers-1 {
		t.Errorf("%d clients shared a key, want %d", len(shared), workers-1)
	}
}
