package utgard

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/bpradana/utgard/internal/vary"
)

// Record contains the synthetic fields and same-origin links passed to renderers.
type Record struct {
	Scenario string            `json:"-"`
	Resource string            `json:"resource"`
	Page     uint64            `json:"-"`
	Fields   map[string]any    `json:"fields"`
	Links    map[string]string `json:"links"`
}

// Renderer encodes a record for one media type. Implementations must be safe for concurrent calls.
type Renderer func(Record) ([]byte, error)

func defaultRenderers() map[string]Renderer {
	return map[string]Renderer{
		"application/json": func(r Record) ([]byte, error) { return json.Marshal(r) },
		"text/plain":       func(r Record) ([]byte, error) { return json.MarshalIndent(r, "", "  ") },
		"application/vnd.oai.openapi+json": func(r Record) ([]byte, error) {
			paths := map[string]any{}
			for label, u := range r.Links {
				paths[u] = map[string]any{"get": map[string]any{"operationId": label, "responses": map[string]any{"200": map[string]string{"description": r.Resource}}}}
			}

			return json.Marshal(map[string]any{"openapi": "3.0.3", "info": map[string]string{"title": "API", "version": "1.0"}, "paths": paths})
		},
		"text/html": func(r Record) ([]byte, error) {
			var b bytes.Buffer

			data, _ := json.Marshal(r.Fields)
			fmt.Fprintf(&b, "<h1>%s</h1><pre>%s</pre>", r.Resource, html.EscapeString(string(data)))

			for _, k := range slices.Sorted(maps.Keys(r.Links)) {
				fmt.Fprintf(&b, `<a rel="nofollow" href="%s">%s</a>`, r.Links[k], k)
			}

			return b.Bytes(), nil
		},
		"application/xml": renderXML,
		"text/csv": func(r Record) ([]byte, error) {
			var b bytes.Buffer

			w := csv.NewWriter(&b)

			for _, m := range []map[string]string{textFields(r.Fields), r.Links} {
				for _, k := range slices.Sorted(maps.Keys(m)) {
					v := m[k]
					if strings.ContainsAny(v[:min(1, len(v))], "=+-@\t\r\n") {
						v = "'" + v
					}

					if err := w.Write([]string{k, v}); err != nil {
						return nil, err
					}
				}
			}

			w.Flush()

			return b.Bytes(), w.Error()
		},
	}
}

// Serve writes a matched response and returns false without writing for unrelated requests.
func (e *Engine) Serve(w http.ResponseWriter, r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)

	out, ok := e.HandleWithMetadata(r.Context(), Request{r.Method, r.URL.EscapedPath(), strings.Join(r.Header.Values("Accept"), ",")}, Metadata{RawQuery: r.URL.RawQuery, UserAgent: r.UserAgent(), PeerIP: ip, Header: func(k string) string {
		if strings.EqualFold(k, "X-Forwarded-For") {
			return strings.Join(r.Header.Values(k), ",")
		}

		return r.Header.Get(k)
	}})
	if !ok {
		return false
	}

	for k, v := range out.Headers {
		if strings.EqualFold(k, "Vary") {
			v = vary.Merge(strings.Join(w.Header().Values(k), ","), v)
		}

		w.Header().Set(k, v)
	}

	w.Header().Set("Content-Type", out.ContentType)
	w.WriteHeader(out.Status)
	_, _ = w.Write(out.Body)

	return true
}

// Middleware wraps next and intercepts only configured decoys.
func (e *Engine) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !e.Serve(w, r) {
			next.ServeHTTP(w, r)
		}
	})
}

// ServeHTTP serves decoys and returns 404 on misses. Use Middleware to preserve other routes.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !e.Serve(w, r) {
		http.NotFound(w, r)
	}
}

// Slog sends every matched event to the supplied logger. Apply sampling at the sink.
func Slog(l *slog.Logger) Observer {
	return ObserverFunc(func(c context.Context, v Event) {
		v.ClientID, v.UserAgent = "", ""
		l.InfoContext(c, "utgard", "event", v)
	})
}

func renderXML(r Record) ([]byte, error) {
	type pair struct {
		Name  string `xml:"name,attr"`
		Value string `xml:",chardata"`
	}

	entries := func(m map[string]string) []pair {
		var result []pair
		for _, k := range slices.Sorted(maps.Keys(m)) {
			result = append(result, pair{k, m[k]})
		}

		return result
	}

	type record struct {
		Resource string `xml:"resource"`
		Fields   []pair `xml:"fields>field"`
		Links    []pair `xml:"links>link"`
	}

	return xml.Marshal(record{r.Resource, entries(textFields(r.Fields)), entries(r.Links)})
}
