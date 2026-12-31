package fiberv2

import (
	"net/http"
	"strings"
	"testing"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/gofiber/fiber/v2"
)

func TestAdapter(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := fiber.New()
	r.Use(New(e))
	r.Get("/real", func(c *fiber.Ctx) error { return c.SendStatus(204) })
	testkit.Check(t, func(q *http.Request) (*http.Response, error) { return r.Test(q) })
}

func TestRegistered(t *testing.T) {
	e, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := fiber.New()
	Register(r, e)
	r.Get("/real", func(c *fiber.Ctx) error { return c.SendStatus(204) })
	testkit.Check(t, func(q *http.Request) (*http.Response, error) { return r.Test(q) })
}
