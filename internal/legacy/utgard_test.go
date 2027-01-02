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

	e, err := New(append(
		[]Option{
			WithDefaultRoutes(),
			WithWarningHandler(nil),
			WithSecret(strings.Repeat("x", 32)),
			WithBudget(Budget{1000000, 1000000, 32, 8192}),
		},
		opts...,
	)...)
	if err != nil {
		tb.Fatal(err)
	}

	return e
}

func request(tb testing.TB, e *Engine, decoy string) Record {
	tb.Helper()

	o, h := e.Handle(context.Background(), Request{"GET", decoy, ""})

	var record Record
	if !h || o.Status != 200 || json.Unmarshal(o.Body, &record) != nil {
		tb.Fatalf("%s: %d", decoy, o.Status)
	}

	if name := e.bindings[decoy]; name != "" {
		record.Scenario = name
		record.Resource = e.catalog[name].Spec.Entry

		return record
	}

	next, valid, linkErr := e.resolveLink(tb.Context(), strings.TrimPrefix(decoy, e.Prefix()))
	if !valid || linkErr != nil {
		tb.Fatal("missing next state")
	}

	record.Scenario = next.N
	record.Resource = next.R
	record.Page = next.Page

	return record
}

func TestAll(t *testing.T) {
	t.Parallel()

	for _, scenario := range engine(t, WithPreset("all")).Scenarios() {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			primary, replica := engine(
				t,
				WithStatelessLinks(true),
				WithScenarios(scenario),
			), engine(
				t,
				WithStatelessLinks(true),
				WithScenarios(scenario),
			)

			path := adminPath
			for range 100 {
				r := request(t, primary, path)
				for _, v := range r.Links {
					require(t, strings.HasPrefix(v, primary.Prefix()), v)

					path = v
				}

				primary, replica = replica, primary
			}
		})
	}
}

func TestSecurity(t *testing.T) {
	t.Parallel()
	decoy := engine(t, WithStatelessLinks(true))
	path := request(t, decoy, adminPath).Links[nextEdge]
	b := engine(t, WithStatelessLinks(true), WithSecret(strings.Repeat("y", 32)), WithPreviousSecret(decoy.secret))
	request(t, b, path)

	for _, v := range []string{path + "!", decoy.link(state{Exp: time.Now().Unix() - 1, N: "organizations"})} {
		o, _ := decoy.Handle(context.Background(), Request{"GET", v, ""})
		if o.Status != 404 {
			t.Fatal(o)
		}
	}

	for _, mime := range []string{
		"text/html",
		"text/plain",
		"application/xml",
		"text/csv",
		fallback,
		"application/vnd.oai.openapi+json",
	} {
		o, _ := decoy.Handle(context.Background(), Request{"GET", path, mime})
		if o.Status != 200 || len(o.Body) > 8192 || o.ContentType != mime {
			t.Fatal(mime)
		}
	}

	_, err := New(
		WithDefaultRoutes(),
		WithSecret(decoy.secret),
		WithScenarioFS(fstest.MapFS{"bad.yaml": {Data: []byte("invalid: field")}}),
	)
	if err == nil {
		t.Fatal("bad scenario accepted")
	}
}

func TestBudget(t *testing.T) {
	t.Parallel()
	a := engine(t, WithBudget(Budget{1, 1, 1, 8192}))
	request(t, a, adminPath)

	o, _ := a.Handle(context.Background(), Request{"GET", adminPath, ""})
	if o.Status != 429 {
		t.Fatal(o)
	}
}

func TestHTTP(t *testing.T) {
	t.Parallel()
	a := engine(t)
	recorder := httptest.NewRecorder()
	a.Middleware(http.NotFoundHandler()).ServeHTTP(
		recorder,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1", nil),
	)

	if recorder.Code != 404 {
		t.Fatal(recorder.Code)
	}
}

func FuzzReference(f *testing.F) {
	a := engine(f)
	f.Add(invalidValue)
	f.Fuzz(func(_ *testing.T, ref string) { a.decode(ref) })
}

func BenchmarkGenerate(b *testing.B) {
	a := engine(b)
	b.ResetTimer()

	for b.Loop() {
		a.Handle(context.Background(), Request{"GET", adminPath, ""})
	}
}

func TestConcurrent(t *testing.T) {
	t.Parallel()
	a := engine(t)

	p := request(t, a, adminPath).Links[nextEdge]
	for range 12 {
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
	f.Fuzz(func(_ *testing.T, s string) {
		_, err := LoadScenario(strings.NewReader(s))
		if err != nil {
			return
		}
	})
}

func TestMetadataIsolation(t *testing.T) {
	t.Parallel()

	var got Event

	e := engine(
		t,
		WithObserver(Multi(
			ObserverFunc(func(context.Context, Event) { panic("observer") }),
			ObserverFunc(func(_ context.Context, v Event) { got = v }),
		)),
	)

	out, _ := e.HandleWithMetadata(
		t.Context(),
		Request{Method: "GET", Path: adminPath},
		Metadata{UserAgent: "artex/1.0\r\n" + strings.Repeat("X", 512)},
	)
	if out.Status != 200 ||
		got.Timestamp.IsZero() ||
		got.Method != http.MethodGet ||
		len(got.UserAgent) > 128 ||
		strings.ContainsAny(got.UserAgent, "\r\n") {
		t.Fatal(got)
	}
}

func mustAs[T any](tb testing.TB, value any) T {
	tb.Helper()

	result, ok := value.(T)
	if !ok {
		tb.Fatalf("unexpected field type %T, expected %T", value, result)
	}

	return result
}

func requireOK(tb testing.TB, err error) {
	tb.Helper()

	if err != nil {
		tb.Fatal(err)
	}
}

func require(tb testing.TB, ok bool, details ...any) {
	tb.Helper()

	if !ok {
		tb.Fatal(details...)
	}
}

func requireEqual[T comparable](tb testing.TB, got, want T) {
	tb.Helper()

	if got != want {
		tb.Fatalf("got %v, want %v", got, want)
	}
}

type testError string

func (reason testError) Error() string { return string(reason) }
