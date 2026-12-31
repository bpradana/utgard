// Package fiberv3 connects Utgard to fiberv3.
package fiberv3

import (
	"strings"

	hp "github.com/bpradana/utgard"
	"github.com/gofiber/fiber/v3"
)

// New returns middleware that forwards unrelated requests.
func New(e *hp.Engine) fiber.Handler {
	return func(c fiber.Ctx) error {
		out, ok := e.HandleWithMetadata(c.Context(), hp.Request{Method: c.Method(), Path: string(c.Request().URI().PathOriginal()), Accept: c.Get("Accept")}, hp.Metadata{RawQuery: string(c.Request().URI().QueryString()), UserAgent: c.Get("User-Agent"), PeerIP: c.RequestCtx().RemoteIP().String(), Header: func(k string) string { return c.Get(k) }})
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
		r.All(p, New(e))
	}
}
