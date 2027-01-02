package utgard_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
)

// blockingObserver holds every event until release is closed.
type blockingObserver struct {
	eventLog

	release chan struct{}
}

func newBlockingObserver() *blockingObserver {
	return &blockingObserver{eventLog: eventLog{}, release: make(chan struct{})}
}

func (o *blockingObserver) Observe(ctx context.Context, event utgard.Event) {
	select {
	case <-o.release:
	case <-ctx.Done():
	}

	o.eventLog.Observe(ctx, event)
}

func repeat(times int, action func()) {
	for range times {
		action()
	}
}

func TestSlowObserverDoesNotDelayRequests(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		observer := newBlockingObserver()
		cfg := config()
		cfg.Observer = observer
		cfg.Limits.Events = 2
		engine := newEngine(t, cfg)
		handler := engine.Middleware(http.NotFoundHandler())
		key := leakedKey(t, handler) // The observer holds the first event and the queue is full.
		start := time.Now()

		synctest.Wait()

		repeat(10, func() {
			do(handler, http.MethodGet, usersPath, nil)
			synctest.Wait()
		})
		repeat(2, func() { do(handler, http.MethodGet, realPath, bearer(key)) })

		if waited := time.Since(start); waited != 0 {
			t.Errorf("requests waited %v for the observer", waited)
		}

		if dropped := engine.Stats().DroppedEvents; dropped != 11 {
			t.Errorf("dropped %d events, want 10 requests and a burst", dropped)
		}

		close(observer.release)

		if critical := observer.critical(); len(critical) != 2 {
			t.Errorf("%d critical events arrived, want 2", len(critical))
		}
	})
}

func TestCloseDeliversQueuedEvents(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		engine := newEngine(t, cfg)
		handler := engine.Middleware(http.NotFoundHandler())

		repeat(50, func() { do(handler, http.MethodGet, usersPath, nil) })

		err := engine.Close(t.Context())
		if err != nil || len(log.with("")) != 50 {
			t.Fatalf("%d requests were reported before Close returned %v", len(log.with("")), err)
		}

		if got := do(handler, http.MethodGet, usersPath, nil); got.Code != http.StatusOK {
			t.Errorf("a closed engine returned %d", got.Code)
		}

		if dropped := engine.Stats().DroppedEvents; dropped != 1 {
			t.Errorf("dropped %d events after Close, want 1", dropped)
		}
	})
}

func TestCloseStopsAtTheDeadline(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		cfg := config()
		cfg.Observer = newBlockingObserver()
		engine := newEngine(t, cfg)

		do(engine.Middleware(http.NotFoundHandler()), http.MethodGet, usersPath, nil)

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := engine.Close(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Close returned %v", err)
		}
	})
}

func TestDroppedCriticalEventsAreCounted(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		observer := newBlockingObserver()
		cfg := config()
		cfg.Observer = observer
		cfg.Limits.Events = 2
		engine := newEngine(t, cfg)
		handler := engine.Middleware(http.NotFoundHandler())
		key := leakedKey(t, handler)

		synctest.Wait()

		repeat(5, func() {
			do(handler, http.MethodGet, realPath, bearer(key))
			synctest.Wait()
		})

		if stats := engine.Stats(); stats.DroppedCritical != 3 || stats.DroppedEvents < 3 {
			t.Errorf("stats %+v, want 3 dropped critical events", stats)
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		err := engine.Close(ctx)

		synctest.Wait()

		// The observer held one event, and the two in the critical lane are lost too.
		if stats := engine.Stats(); err == nil || stats.DroppedCritical != 5 {
			t.Errorf("after Close: %+v, %v", stats, err)
		}
	})
}
