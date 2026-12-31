// Package fiberv2 connects Utgard to fiberv2.
package fiberv2

import (
	"bytes"
	"strings"

	hp "github.com/bpradana/utgard"
	"github.com/bpradana/utgard/internal/vary"
	"github.com/gofiber/fiber/v2"
)

// New returns middleware that forwards unrelated requests.
func New(e *hp.Engine) fiber.Handler {
	return func(c *fiber.Ctx) error {
		out, ok := e.HandleWithMetadata(c.UserContext(), hp.Request{Method: c.Method(), Path: string(c.Request().URI().PathOriginal()), Accept: string(bytes.Join(c.Request().Header.PeekAll("Accept"), []byte(",")))}, hp.Metadata{RawQuery: string(c.Request().URI().QueryString()), UserAgent: c.Get("User-Agent"), PeerIP: c.Context().RemoteIP().String(), Header: func(k string) string {
			if strings.EqualFold(k, "X-Forwarded-For") {
				return string(bytes.Join(c.Request().Header.PeekAll(k), []byte(",")))
			}

			return c.Get(k)
		}})
		if !ok {
			return c.Next()
		}

		for k, v := range out.Headers {
			if strings.EqualFold(k, "Vary") {
				v = vary.Merge(string(bytes.Join(c.Response().Header.PeekAll("Vary"), []byte(","))), v)
			}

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
