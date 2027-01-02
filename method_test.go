package utgard_test

import (
	"net/http"
	"testing"
	"testing/synctest"
)

// A visitor chooses the method, so an event must not repeat an invented one.
func TestEventsNameOnlyKnownMethods(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		log := &eventLog{}
		cfg := config()
		cfg.Observer = log
		handler := newEngine(t, cfg).Middleware(unreachable(t))

		for sent, want := range map[string]string{
			http.MethodDelete: http.MethodDelete, "QUERY": "QUERY", "get": "other", "X-alice-4411": "other",
		} {
			log.reset()

			if got := do(handler, sent, usersPath, nil); got.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s: status %d", sent, got.Code)
			}

			if got := last(log).Method; got != want {
				t.Errorf("%s is reported as %q, want %q", sent, got, want)
			}
		}
	})
}
