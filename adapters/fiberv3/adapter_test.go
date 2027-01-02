package fiberv3_test

import (
	"net"
	"net/http"
	"testing"
	"time"

	adapter "github.com/bpradana/utgard/adapters/fiberv3"
	"github.com/bpradana/utgard/internal/adaptertest"
	"github.com/gofiber/fiber/v3"
)

func TestAdapter(t *testing.T) {
	t.Parallel()
	adaptertest.Run(t, start(false))
}

func TestStreamedBodies(t *testing.T) {
	t.Parallel()
	adaptertest.Run(t, start(true))
	adaptertest.StopsReading(t, start(true))
}

func start(stream bool) adaptertest.Start {
	return func(t *testing.T, host *adaptertest.Host) string {
		t.Helper()

		app := fiber.New(fiber.Config{StreamRequestBody: stream})
		app.Use(func(c fiber.Ctx) error {
			c.Set(adaptertest.HostHeader, "1")

			return c.Next()
		})
		app.Use(adapter.New(host.Engine))

		reached := func(handler fiber.Handler) fiber.Handler {
			return func(c fiber.Ctx) error {
				host.Reached()

				return handler(c)
			}
		}

		app.Get(adaptertest.RealPath, reached(func(c fiber.Ctx) error { return c.SendString("real") }))
		app.Get(adaptertest.ChildPath, reached(func(c fiber.Ctx) error { return c.SendString("child") }))
		app.Get(adaptertest.FailingPath, reached(func(fiber.Ctx) error { return fiber.NewError(http.StatusTeapot) }))
		app.Post(adaptertest.RealPath, reached(func(c fiber.Ctx) error { return c.Send(c.Body()) }))

		return serve(t, app)
	}
}

func serve(t *testing.T, app *fiber.App) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	stopped := make(chan error, 1)

	go func() { stopped <- app.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true}) }()

	t.Cleanup(func() {
		err := app.ShutdownWithTimeout(5 * time.Second)
		if err != nil {
			t.Error(err)
		}

		err = <-stopped
		if err != nil {
			t.Error(err)
		}
	})

	return "http://" + listener.Addr().String()
}
