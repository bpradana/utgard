package utgard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func engine(tb testing.TB, opts ...Option) *Engine {
	tb.Helper()

	e, err := New(append([]Option{WithDefaultRoutes(), WithWarningHandler(nil), WithSecret(strings.Repeat("x", 32)), WithBudget(Budget{1000000, 1000000, 32, 8192})}, opts...)...)
	if err != nil {
		tb.Fatal(err)
	}

	return e
}

func request(tb testing.TB, e *Engine, p string) Record {
	tb.Helper()

	o, h := e.Handle(context.Background(), Request{"GET", p, ""})

	var r Record
	if !h || o.Status != 200 || json.Unmarshal(o.Body, &r) != nil {
		tb.Fatalf("%s: %d", p, o.Status)
	}

	if name := e.bindings[p]; name != "" {
		r.Scenario = name
		r.Resource = e.catalog[name].Spec.Entry

		return r
	}

	next, valid, _ := e.resolveLink(tb.Context(), strings.TrimPrefix(p, e.Prefix()))
	if !valid {
		tb.Fatal("missing next state")
	}

	r.Scenario = next.N
	r.Resource = next.R
	r.Page = next.Page

	return r
}

func TestAll(t *testing.T) {
	for _, n := range engine(t, WithPreset("all")).Scenarios() {
		t.Run(n, func(t *testing.T) {
			a, b := engine(t, WithStatelessLinks(true), WithScenarios(n)), engine(t, WithStatelessLinks(true), WithScenarios(n))

			p := "/api/admin"
			for i := 0; i < 100; i++ {
				r := request(t, a, p)
				for _, v := range r.Links {
					if !strings.HasPrefix(v, a.Prefix()) {
						t.Fatal(v)
					}

					p = v
				}

				a, b = b, a
			}
		})
	}
}

func TestSecurity(t *testing.T) {
	a := engine(t, WithStatelessLinks(true))
	p := request(t, a, "/api/admin").Links["next"]
	b := engine(t, WithStatelessLinks(true), WithSecret(strings.Repeat("y", 32)), WithPreviousSecret(a.secret))
	request(t, b, p)

	for _, v := range []string{p + "!", a.link(state{Exp: time.Now().Unix() - 1, N: "organizations"})} {
		o, _ := a.Handle(context.Background(), Request{"GET", v, ""})
		if o.Status != 404 {
			t.Fatal(o)
		}
	}

	for _, m := range []string{"text/html", "text/plain", "application/xml", "text/csv", "application/json", "application/vnd.oai.openapi+json"} {
		o, _ := a.Handle(context.Background(), Request{"GET", p, m})
		if o.Status != 200 || len(o.Body) > 8192 || o.ContentType != m {
			t.Fatal(m)
		}
	}

	if _, err := New(WithDefaultRoutes(), WithSecret(a.secret), WithScenarioFS(fstest.MapFS{"bad.yaml": {Data: []byte("invalid: field")}})); err == nil {
		t.Fatal("bad scenario accepted")
	}
}

func TestBudget(t *testing.T) {
	a := engine(t, WithBudget(Budget{1, 1, 1, 8192}))
	request(t, a, "/api/admin")

	o, _ := a.Handle(context.Background(), Request{"GET", "/api/admin", ""})
	if o.Status != 429 {
		t.Fatal(o)
	}
}

func TestHTTP(t *testing.T) {
	a := engine(t)
	w := httptest.NewRecorder()
	a.Middleware(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest("GET", "/api/v1", nil))

	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func FuzzReference(f *testing.F) {
	a := engine(f)
	f.Add("invalid")
	f.Fuzz(func(_ *testing.T, ref string) { a.decode(ref) })
}

func BenchmarkGenerate(b *testing.B) {
	a := engine(b)
	b.ResetTimer()

	for b.Loop() {
		a.Handle(context.Background(), Request{"GET", "/api/admin", ""})
	}
}

func TestConcurrent(t *testing.T) {
	t.Parallel()
	a := engine(t)

	p := request(t, a, "/api/admin").Links["next"]
	for i := 0; i < 12; i++ {
		t.Run("replica", func(t *testing.T) { t.Parallel(); request(t, a, p) })
	}
}

func TestPassthrough(t *testing.T) {
	a := engine(t)
	if got := testing.AllocsPerRun(1000, func() {
		_, handled := a.Handle(context.Background(), Request{Method: "GET", Path: "/api/v1/chat"})
		if handled {
			t.Fatal("intercepted")
		}
	}); got != 0 {
		t.Fatalf("%v allocations", got)
	}
}

func FuzzScenario(f *testing.F) {
	f.Add("kind: Scenario")
	f.Fuzz(func(_ *testing.T, s string) { _, _ = LoadScenario(strings.NewReader(s)) })
}

func TestMetadataIsolation(t *testing.T) {
	var got Event

	e := engine(t, WithObserver(Multi(ObserverFunc(func(context.Context, Event) { panic("observer") }), ObserverFunc(func(_ context.Context, v Event) { got = v }))))

	out, _ := e.HandleWithMetadata(t.Context(), Request{Method: "GET", Path: "/api/admin"}, Metadata{UserAgent: "artex/1.0\r\n" + strings.Repeat("X", 512)})
	if out.Status != 200 || got.Timestamp.IsZero() || got.Method != "GET" || len(got.UserAgent) > 128 || strings.ContainsAny(got.UserAgent, "\r\n") {
		t.Fatal(got)
	}
}
