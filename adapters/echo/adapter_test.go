package echo

import (
	"strings"
	"testing"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/labstack/echo/v5"
)

func TestAdapter(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := echo.New()
	r.Use(New(e))
	r.GET("/real", func(c *echo.Context) error { return c.NoContent(204) })
	testkit.HTTP(t, r)
}

func TestRegistered(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := echo.New()
	Register(r, e)
	r.GET("/real", func(c *echo.Context) error { return c.NoContent(204) })
	testkit.HTTP(t, r)
}
