package utgard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/track"
)

// decideConfig blocks or throttles a client, named by X-Client, for an hour after it uses a decoy key.
func decideConfig(action utgard.Action) utgard.Config {
	cfg := config()
	cfg.Identify = func(r *http.Request) string { return r.Header.Get("X-Client") }
	cfg.Decide = func(_ context.Context, event utgard.Event) utgard.Decision {
		if !event.Critical {
			return utgard.Decision{}
		}

		return utgard.Decision{Action: action, Until: time.Now().Add(time.Hour)}
	}

	return cfg
}

func as(client, key string) http.Header {
	header := http.Header{"X-Client": {client}}
	if key != "" {
		header.Set("Authorization", "Bearer "+key)
	}

	return header
}

func teapot() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
}

func assertStatus(t *testing.T, handler http.Handler, path string, header http.Header, want int) {
	t.Helper()

	got := do(handler, http.MethodGet, path, header)

	synctest.Wait()

	if got.Code != want {
		t.Errorf("GET %s as %s: %d, want %d", path, header.Get("X-Client"), got.Code, want)
	}
}

func TestBlockUntilExpiry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		handler := newEngine(t, decideConfig(utgard.Block)).Middleware(teapot())
		key := leakedKey(t, handler)

		assertStatus(t, handler, realPath, as("mallory", key), http.StatusTeapot)
		assertStatus(t, handler, realPath, as("mallory", ""), http.StatusForbidden)
		assertStatus(t, handler, usersPath, as("mallory", ""), http.StatusForbidden)
		assertStatus(t, handler, realPath, as("alice", ""), http.StatusTeapot)
		time.Sleep(time.Hour)
		assertStatus(t, handler, realPath, as("mallory", ""), http.StatusTeapot)
	})
}

func TestThrottle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		handler := newEngine(t, decideConfig(utgard.Throttle)).Middleware(teapot())
		assertStatus(t, handler, realPath, as("mallory", leakedKey(t, handler)), http.StatusTeapot)

		allowed := 0

		repeat(50, func() {
			if do(handler, http.MethodGet, realPath, as("mallory", "")).Code == http.StatusTeapot {
				allowed++
			}
		})

		if allowed != 5 {
			t.Errorf("%d of 50 requests passed, want 5", allowed)
		}

		time.Sleep(time.Second)
		assertStatus(t, handler, realPath, as("mallory", ""), http.StatusTeapot)
		assertStatus(t, handler, realPath, as("mallory", ""), http.StatusTooManyRequests)
	})
}

// Every request with a key is critical, so Decide throttles the client again each time. That must not refill its
// budget.
func TestRepeatedThrottleKeepsTheBudget(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		handler := newEngine(t, decideConfig(utgard.Throttle)).Middleware(teapot())
		header := as("mallory", leakedKey(t, handler))
		allowed := 0

		repeat(30, func() {
			if do(handler, http.MethodGet, realPath, header).Code == http.StatusTeapot {
				allowed++
			}

			synctest.Wait() // Decide runs after every request.
		})

		// The first request is not throttled yet. The budget is 5 more.
		if allowed != 6 {
			t.Errorf("%d of 30 requests passed, want 6", allowed)
		}
	})
}

func TestConcurrentThrottleKeepsTheBudget(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		handler := newEngine(t, decideConfig(utgard.Throttle)).Middleware(teapot())
		header := as("mallory", leakedKey(t, handler))

		do(handler, http.MethodGet, realPath, header)
		synctest.Wait()

		var allowed atomic.Int64

		for range 20 {
			go repeat(10, func() {
				if do(handler, http.MethodGet, realPath, header).Code == http.StatusTeapot {
					allowed.Add(1)
				}
			})
		}

		synctest.Wait()

		if allowed.Load() != 5 {
			t.Errorf("%d of 200 concurrent requests passed, want 5", allowed.Load())
		}
	})
}

func TestUnsafeDecisionsAreIgnored(t *testing.T) {
	t.Parallel()

	for name, decide := range map[string]func(context.Context, utgard.Event) utgard.Decision{
		"no expiry": func(context.Context, utgard.Event) utgard.Decision { return utgard.Decision{Action: utgard.Block} },
		"past": func(context.Context, utgard.Event) utgard.Decision {
			return utgard.Decision{Action: utgard.Block, Until: time.Now().Add(-time.Second)}
		},
		"unknown action": func(context.Context, utgard.Event) utgard.Decision {
			return utgard.Decision{Action: 9, Until: time.Now().Add(time.Hour)}
		},
		"panics": func(context.Context, utgard.Event) utgard.Decision { panic("decide") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				cfg := decideConfig(utgard.Block)
				cfg.Decide = decide
				handler := newEngine(t, cfg).Middleware(teapot())

				assertStatus(t, handler, usersPath, as("mallory", ""), http.StatusOK)
				assertStatus(t, handler, realPath, as("mallory", ""), http.StatusTeapot)
			})
		})
	}
}

func TestUnidentifiedClientsAreNeverBlocked(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		handler := newEngine(t, decideConfig(utgard.Block)).Middleware(teapot())

		assertStatus(t, handler, realPath, as("", leakedKey(t, handler)), http.StatusTeapot)
		assertStatus(t, handler, realPath, as("", ""), http.StatusTeapot)
	})
}

func TestReplicasShareTrackingAndDecisions(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := decideConfig(utgard.Block)
		cfg.Store = track.NewMemory(1000)
		cfg.Observer = log
		first, second := newEngine(t, cfg).Middleware(teapot()), newEngine(t, cfg).Middleware(teapot())

		assertStatus(t, first, usersPath, as("mallory", ""), http.StatusOK)
		assertStatus(t, second, usersPath, as("mallory", ""), http.StatusOK)

		if touches := log.with(utgard.SignalFirstTouch); len(touches) != 1 {
			t.Errorf("two replicas raised %d first touches", len(touches))
		}

		assertStatus(t, second, realPath, as("mallory", ""), http.StatusTeapot)
		assertStatus(t, first, realPath, as("mallory", leakedKey(t, first)), http.StatusTeapot)
		time.Sleep(11 * time.Second)
		assertStatus(t, second, realPath, as("mallory", ""), http.StatusTeapot) // Starts the lookup.
		assertStatus(t, second, realPath, as("mallory", ""), http.StatusForbidden)
	})
}

// faultyStore fails every call until fail is nil.
type faultyStore struct {
	*track.Memory

	fail  func(context.Context) error
	calls int
}

func (s *faultyStore) Add(ctx context.Context, set, member string, ttl time.Duration) (int, bool, error) {
	s.calls++

	if s.fail != nil {
		return 0, false, s.fail(ctx)
	}

	return s.Memory.Add(ctx, set, member, ttl) //nolint:wrapcheck // Memory never fails.
}

func (s *faultyStore) Get(ctx context.Context, key string) (string, bool, error) {
	s.calls++

	if s.fail != nil {
		return "", false, s.fail(ctx)
	}

	return s.Memory.Get(ctx, key) //nolint:wrapcheck // Memory never fails.
}

func TestBrokenStoreFallsBackToLocalTracking(t *testing.T) {
	t.Parallel()

	for name, fail := range map[string]func(context.Context) error{
		"error":  func(context.Context) error { return errBroken },
		"panics": func(context.Context) error { panic("store") },
		"slow": func(ctx context.Context) error {
			<-ctx.Done()

			return errBroken
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				store := &faultyStore{Memory: track.NewMemory(1000), fail: fail, calls: 0}
				log := &eventLog{}
				cfg := config()
				cfg.Store = store
				cfg.Observer = log
				engine := newEngine(t, cfg)
				handler := engine.Middleware(unreachable(t))

				assertOutage(t, engine, handler, log, store)
				synctest.Wait()

				store.fail = nil

				time.Sleep(5 * time.Second)
				do(handler, http.MethodGet, usersPath, nil)
				synctest.Wait()

				if engine.Stats().Degraded {
					t.Error("still degraded after the store recovered")
				}
			})
		})
	}
}

func assertOutage(t *testing.T, engine *utgard.Engine, handler http.Handler, log *eventLog, store *faultyStore) {
	t.Helper()

	start := time.Now()

	repeat(12, func() { do(handler, http.MethodGet, usersPath, nil) })

	if waited := time.Since(start); waited != 0 {
		t.Errorf("requests waited %v for the store", waited)
	}

	time.Sleep(time.Second)
	assertSignals(t, log, utgard.SignalFirstTouch, utgard.SignalBurst)

	if !engine.Stats().Degraded || store.calls != 1 {
		t.Errorf("degraded is %v after %d calls", engine.Stats().Degraded, store.calls)
	}
}

func TestDecideNeedsIdentify(t *testing.T) {
	t.Parallel()

	cfg := decideConfig(utgard.Block)
	cfg.Identify = nil

	_, err := utgard.New(cfg)
	if err == nil {
		t.Fatal("Decide without Identify was accepted")
	}
}

func TestPanicInIdentifyDoesNotBlock(t *testing.T) {
	t.Parallel()

	cfg := decideConfig(utgard.Block)
	cfg.Identify = func(*http.Request) string { panic("identify") }

	got := httptest.NewRecorder()
	newEngine(t, cfg).Middleware(teapot()).ServeHTTP(got,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, realPath, nil))

	if got.Code != http.StatusTeapot {
		t.Fatalf("got %d", got.Code)
	}
}
