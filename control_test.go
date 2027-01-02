package utgard_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/track"
)

// replicas returns two engines that share a store and one log.
func replicas(t *testing.T, log *eventLog) (*utgard.Engine, *utgard.Engine) {
	t.Helper()

	cfg := decideConfig(utgard.Block)
	cfg.Store = track.NewMemory(1000)
	cfg.Observer = log

	return newEngine(t, cfg), newEngine(t, cfg)
}

// blockEverywhere makes both replicas refuse mallory.
func blockEverywhere(t *testing.T, first, second http.Handler) {
	t.Helper()

	assertStatus(t, first, realPath, as("mallory", leakedKey(t, first)), http.StatusTeapot)
	assertStatus(t, second, realPath, as("mallory", ""), http.StatusTeapot) // Starts the lookup.
	assertStatus(t, first, realPath, as("mallory", ""), http.StatusForbidden)
	assertStatus(t, second, realPath, as("mallory", ""), http.StatusForbidden)
}

func TestReleaseReachesEveryReplica(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		one, two := replicas(t, log)
		first, second := one.Middleware(teapot()), two.Middleware(teapot())
		blockEverywhere(t, first, second)

		err := one.Release(t.Context(), "mallory")
		if err != nil {
			t.Fatal(err)
		}

		assertStatus(t, first, realPath, as("mallory", ""), http.StatusTeapot)
		time.Sleep(10 * time.Second)
		assertStatus(t, second, realPath, as("mallory", ""), http.StatusForbidden) // Starts the lookup.
		assertStatus(t, second, realPath, as("mallory", ""), http.StatusTeapot)

		released := log.with(utgard.SignalReleased)
		if len(released) != 1 || released[0].Client != "mallory" || released[0].Critical {
			t.Errorf("unexpected release events %+v", released)
		}

		// A new signal blocks again.
		assertStatus(t, first, realPath, as("mallory", leakedKey(t, first)), http.StatusTeapot)
		assertStatus(t, first, realPath, as("mallory", ""), http.StatusForbidden)
	})
}

func TestEnforcementSwitchReachesEveryReplica(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one, two := replicas(t, &eventLog{})
		first, second := one.Middleware(teapot()), two.Middleware(teapot())
		blockEverywhere(t, first, second)

		for _, enabled := range []bool{false, true} {
			now, before := http.StatusForbidden, http.StatusTeapot
			if !enabled {
				now, before = before, now
			}

			err := one.SetEnforcement(t.Context(), enabled)
			if err != nil {
				t.Fatal(err)
			}

			assertStatus(t, first, realPath, as("mallory", ""), now)
			time.Sleep(10 * time.Second)
			assertStatus(t, second, realPath, as("mallory", ""), before) // Starts the lookup.
			assertStatus(t, second, realPath, as("mallory", ""), now)
		}
	})
}

// A replica that starts while enforcement is off must not enforce.
func TestNewReplicaLearnsTheSwitch(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		one, two := replicas(t, &eventLog{})

		err := one.SetEnforcement(t.Context(), false)
		if err != nil {
			t.Fatal(err)
		}

		second := two.Middleware(teapot())
		assertStatus(t, second, realPath, as("mallory", leakedKey(t, second)), http.StatusTeapot)
		assertStatus(t, second, realPath, as("mallory", ""), http.StatusTeapot)
	})
}

// The caller must learn that other replicas still block, but this replica obeys at once.
func TestControlsReportABrokenStore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		cfg := decideConfig(utgard.Block)
		cfg.Store = brokenPut{track.NewMemory(1000)}
		engine := newEngine(t, cfg)
		handler := engine.Middleware(teapot())

		assertStatus(t, handler, realPath, as("mallory", leakedKey(t, handler)), http.StatusTeapot)
		assertStatus(t, handler, realPath, as("mallory", ""), http.StatusForbidden)

		err := engine.Release(t.Context(), "mallory")
		if !errors.Is(err, errBroken) {
			t.Errorf("Release returned %v", err)
		}

		assertStatus(t, handler, realPath, as("mallory", ""), http.StatusTeapot)

		err = engine.SetEnforcement(t.Context(), false)
		if !errors.Is(err, errBroken) {
			t.Errorf("SetEnforcement returned %v", err)
		}
	})
}

type brokenPut struct{ *track.Memory }

func (brokenPut) Put(context.Context, string, string, time.Duration) error { return errBroken }

func TestControlsNeedDecide(t *testing.T) {
	t.Parallel()

	watching := newEngine(t, config())
	if watching.Release(t.Context(), "mallory") == nil || watching.SetEnforcement(t.Context(), false) == nil {
		t.Error("an engine without Decide accepted a control")
	}

	if newEngine(t, decideConfig(utgard.Block)).Release(t.Context(), "") == nil {
		t.Error("an empty client was released")
	}
}
