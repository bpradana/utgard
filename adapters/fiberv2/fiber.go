// Package fiberv2 connects Utgard to Fiber v2.
package fiberv2

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/bpradana/utgard"
	"github.com/gofiber/fiber/v2"
)

// New returns middleware for fiber.App.Use. Put it before middleware that writes responses or checks credentials.
func New(engine *utgard.Engine) fiber.Handler {
	return func(c *fiber.Ctx) error {
		r, err := newRequest(c)
		if err != nil {
			return c.Next()
		}

		var failure error

		passed := false
		reply := &writer{header: http.Header{}}

		engine.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			passed = true
			failure = c.Next()
		})).ServeHTTP(reply, r)

		if passed {
			return failure //nolint:wrapcheck // The error belongs to the host.
		}

		return reply.send(c)
	}
}

// newRequest copies everything except the body. Fiber reuses the memory of a request, but events outlive it.
func newRequest(c *fiber.Ctx) (*http.Request, error) {
	raw := c.Request()
	uri := string(raw.Header.RequestURI())

	target, err := url.ParseRequestURI(uri)
	if err != nil {
		return nil, fmt.Errorf("parse request URI: %w", err)
	}

	header := http.Header{}

	raw.Header.VisitAll(func(name, value []byte) { header.Add(string(name), string(value)) })

	r := &http.Request{
		Method:        string(raw.Header.Method()),
		URL:           target,
		Proto:         string(raw.Header.Protocol()),
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          io.NopCloser(&body{c: c}),
		ContentLength: int64(raw.Header.ContentLength()),
		Host:          string(raw.Header.Host()),
		RemoteAddr:    c.Context().RemoteAddr().String(),
		RequestURI:    uri,
	}

	return r.WithContext(c.UserContext()), nil
}

// body reads the request body only when a trap asks for it. A streamed body of a real request stays untouched.
type body struct {
	c      *fiber.Ctx
	reader io.Reader
}

func (b *body) Read(buffer []byte) (int, error) {
	if b.reader == nil {
		raw := b.c.Request()
		if raw.IsBodyStream() {
			b.reader = raw.BodyStream()
		} else {
			b.reader = bytes.NewReader(raw.Body())
		}
	}

	return b.reader.Read(buffer) //nolint:wrapcheck // Callers compare with io.EOF.
}

// writer holds a response until the engine has finished it.
type writer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *writer) Header() http.Header { return w.header }

func (w *writer) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *writer) Write(content []byte) (int, error) {
	w.WriteHeader(http.StatusOK)

	return w.body.Write(content) //nolint:wrapcheck // A buffer never fails.
}

func (w *writer) send(c *fiber.Ctx) error {
	header := &c.Response().Header

	for name, values := range w.header {
		header.Del(name)

		for _, value := range values {
			header.Add(name, value)
		}
	}

	w.WriteHeader(http.StatusOK)

	return c.Status(w.status).Send(w.body.Bytes()) //nolint:wrapcheck // Fiber handles its own errors.
}
