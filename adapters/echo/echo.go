// Package echo connects Utgard to echo.
package echo

import (
	"strings"

	hp "github.com/bpradana/utgard"
	"github.com/labstack/echo/v5"
)

// New returns middleware that forwards unrelated requests.
func New(e *hp.Engine) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if e.Serve(c.Response(), c.Request()) {
				return nil
			}

			return next(c)
		}
	}
}

// Register mounts individual routes as an alternative to middleware.
func Register(r *echo.Echo, e *hp.Engine) {
	for _, p := range e.Routes() {
		p = strings.ReplaceAll(p, "{ref}", ":ref")
		h := New(e)(func(c *echo.Context) error { return c.NoContent(404) })
		r.GET(p, h)
		r.HEAD(p, h)
	}
}
