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
	return func(ctx *fiber.Ctx) error {
		out, ok := e.HandleWithMetadata(
			ctx.UserContext(),
			hp.Request{
				Method: ctx.Method(),
				Path:   string(ctx.Request().URI().PathOriginal()),
				Accept: string(bytes.Join(ctx.Request().Header.PeekAll("Accept"), []byte(","))),
			},
			hp.Metadata{
				RawQuery:  string(ctx.Request().URI().QueryString()),
				UserAgent: ctx.Get("User-Agent"),
				PeerIP:    ctx.Context().RemoteIP().String(),
				Header: func(k string) string {
					if strings.EqualFold(k, "X-Forwarded-For") {
						return string(bytes.Join(ctx.Request().Header.PeekAll(k), []byte(",")))
					}

					return ctx.Get(k)
				},
			},
		)
		if !ok {
			return ctx.Next()
		}

		writeHeaders(ctx, out)

		return ctx.Status(out.Status).Send(out.Body)
	}
}

// Register mounts individual routes as an alternative to middleware.
func Register(r fiber.Router, e *hp.Engine) {
	for _, p := range e.Routes() {
		p = strings.ReplaceAll(p, "{ref}", ":ref")
		r.All(p, New(e))
	}
}

func writeHeaders(ctx *fiber.Ctx, out hp.Response) {
	for k, v := range out.Headers {
		if strings.EqualFold(k, "Vary") {
			v = vary.Merge(string(bytes.Join(ctx.Response().Header.PeekAll("Vary"), []byte(","))), v)
		}

		ctx.Set(k, v)
	}

	ctx.Set("Content-Type", out.ContentType)
}
