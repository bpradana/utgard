// Package fiberv2 connects Utgard to fiberv2.
package fiberv2

import (
	"strings"

	hp "github.com/bpradana/utgard"
	"github.com/gofiber/fiber/v2"
)

// New returns middleware that forwards unrelated requests.
func New(e *hp.Engine) fiber.Handler {
	return func(c *fiber.Ctx) error {
		out, ok := e.HandleWithMetadata(c.UserContext(), hp.Request{Method: c.Method(), Path: c.Path(), Accept: c.Get("Accept")}, hp.Metadata{UserAgent: c.Get("User-Agent")})
		if !ok {
			return c.Next()
		}

		for k, v := range out.Headers {
			c.Set(k, v)
		}

		c.Set("Content-Type", out.ContentType)

		return c.Status(out.Status).Send(out.Body)
	}
}

// Register mounts individual routes as an alternative to middleware.
func Register(r fiber.Router, e *hp.Engine) {
	for _, p := range e.Routes() {
		p = strings.ReplaceAll(p, "{ref}", ":ref")
		r.Get(p, New(e))
		r.Head(p, New(e))
	}
}
