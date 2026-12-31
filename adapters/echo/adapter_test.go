package echo_test

import (
	"strings"
	"testing"

	subject "github.com/bpradana/utgard/adapters/echo"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/labstack/echo/v5"
)

func TestAdapter(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := echo.New()
	r.Use(subject.New(decoy))
	r.GET("/real", func(c *echo.Context) error { return c.NoContent(204) })
	testkit.HTTP(t, r)
}

func TestRegistered(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := echo.New()
	subject.Register(r, decoy)
	r.GET("/real", func(c *echo.Context) error { return c.NoContent(204) })
	testkit.HTTP(t, r)
}
