// Package echo connects Utgard to Echo.
package echo

import (
	"net/http"

	"github.com/bpradana/utgard"
	"github.com/labstack/echo/v5"
)

// New returns middleware for echo.Echo.Use. Put it before middleware that writes responses or checks credentials.
func New(engine *utgard.Engine) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			var failure error

			host := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { failure = next(c) })

			engine.Middleware(host).ServeHTTP(c.Response(), c.Request())

			return failure
		}
	}
}
