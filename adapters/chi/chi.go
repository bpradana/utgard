// Package chi connects Utgard to chi.
package chi

import (
	"net/http"

	hp "github.com/bpradana/utgard"
	"github.com/go-chi/chi/v5"
)

// New returns middleware that forwards unrelated requests.
func New(e *hp.Engine) func(http.Handler) http.Handler { return e.Middleware }

// Register mounts individual routes as an alternative to middleware.
func Register(r chi.Router, e *hp.Engine) {
	for _, p := range e.Routes() {
		r.Get(p, e.ServeHTTP)
		r.Head(p, e.ServeHTTP)
	}
}
