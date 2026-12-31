package fiberv2_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	subject "github.com/bpradana/utgard/adapters/fiberv2"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/testkit"
	"github.com/gofiber/fiber/v2"
)

func TestAdapter(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := fiber.New()
	r.Use(subject.New(decoy))
	r.Get("/real", func(c *fiber.Ctx) error { return c.SendStatus(204) })
	testkit.Check(t, func(q *http.Request) (*http.Response, error) { return r.Test(q) })
}

func TestRegistered(t *testing.T) {
	t.Parallel()

	decoy, err := hp.New(hp.WithDefaultRoutes(), hp.WithSecret(strings.Repeat("x", 32)))
	if err != nil {
		t.Fatal(err)
	}

	r := fiber.New()
	subject.Register(r, decoy)
	r.Get("/real", func(c *fiber.Ctx) error { return c.SendStatus(204) })
	testkit.Check(t, func(q *http.Request) (*http.Response, error) { return r.Test(q) })
}

func TestSplitForwardedHeaders(t *testing.T) {
	t.Parallel()

	got := make(chan string, 1)

	decoy, err := hp.New(
		hp.WithDefaultRoutes(),
		hp.WithSecret(strings.Repeat("x", 32)),
		hp.WithClientID(func(_ context.Context, m hp.Metadata) string {
			got <- m.Header("X-Forwarded-For")

			return "observer"
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Set("Vary", "Origin, Accept-Encoding")

		return c.Next()
	})
	app.Use(subject.New(decoy))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/admin", nil)
	req.Header.Add("X-Forwarded-For", "192.0.2.1")
	req.Header.Add("X-Forwarded-For", "192.0.2.2")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		closeErr := resp.Body.Close()
		if closeErr != nil {
			t.Error(closeErr)
		}
	}()

	if value := resp.Header.Get("Vary"); value != "Origin, Accept-Encoding, Accept" {
		t.Fatal(value)
	}

	select {
	case v := <-got:
		if v != "192.0.2.1,192.0.2.2" {
			t.Fatal(v)
		}
	default:
		t.Fatal("missing identity")
	}
}
