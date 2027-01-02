package echo_test

import (
	"net/http"
	"testing"

	adapter "github.com/bpradana/utgard/adapters/echo"
	"github.com/bpradana/utgard/internal/adaptertest"
	"github.com/labstack/echo/v5"
)

func TestAdapter(t *testing.T) {
	t.Parallel()
	adaptertest.Run(t, start)
}

func start(t *testing.T, host *adaptertest.Host) string {
	t.Helper()

	router := echo.New()
	router.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set(adaptertest.HostHeader, "1")

			return next(c)
		}
	})
	router.Use(adapter.New(host.Engine))

	reached := func(handler echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			host.Reached()

			return handler(c)
		}
	}

	router.GET(adaptertest.RealPath, reached(func(c *echo.Context) error { return c.String(http.StatusOK, "real") }))
	router.GET(adaptertest.ChildPath, reached(func(c *echo.Context) error { return c.String(http.StatusOK, "child") }))
	router.GET(adaptertest.FailingPath, reached(func(*echo.Context) error {
		return echo.NewHTTPError(http.StatusTeapot, "failed")
	}))
	router.POST(adaptertest.RealPath, reached(func(c *echo.Context) error {
		adaptertest.Echo(c.Response(), c.Request())

		return nil
	}))

	return adaptertest.Serve(t, router)
}
