// Package chi connects Utgard to chi.
package chi

import (
	"net/http"

	"github.com/bpradana/utgard"
)

// New returns middleware for chi.Router.Use. Put it before middleware that writes responses or checks credentials.
func New(engine *utgard.Engine) func(http.Handler) http.Handler {
	return engine.Middleware
}
