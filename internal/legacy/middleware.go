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

	"github.com/bpradana/utgard/internal/legacy/internal/vary"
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

func (e *Engine) defaultRenderers() map[string]Renderer {
	return map[string]Renderer{
		fallback:                           func(r Record) ([]byte, error) { return json.Marshal(r) },
		"text/plain":                       func(r Record) ([]byte, error) { return json.MarshalIndent(r, "", "  ") },
		"application/vnd.oai.openapi+json": e.renderOpenAPI,
		"text/html":                        renderHTML,
		"application/xml":                  renderXML,
		"text/csv":                         renderCSV,
	}
}

// Serve writes a matched response and returns false without writing for unrelated requests.
func (e *Engine) Serve(w http.ResponseWriter, r *http.Request) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = ""
	}

	out, ok := e.HandleWithMetadata(r.Context(),
		Request{r.Method, r.URL.EscapedPath(), strings.Join(r.Header.Values("Accept"), ",")},
		Metadata{RawQuery: r.URL.RawQuery, UserAgent: r.UserAgent(), PeerIP: ip, Header: func(k string) string {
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

	_, err = w.Write(out.Body)
	if err != nil {
		// Headers are committed. Never fall through to the host handler.
		return true
	}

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

func renderXML(rec Record) ([]byte, error) {
	type pair struct {
		Name  string `xml:"name,attr"`
		Value string `xml:",chardata"`
	}

	entries := func(m map[string]string) []pair {
		result := make([]pair, 0, len(m))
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

	body, err := xml.Marshal(record{rec.Resource, entries(textFields(rec.Fields)), entries(rec.Links)})
	if err != nil {
		return nil, fmt.Errorf("render XML: %w", err)
	}

	return body, nil
}

func renderCSV(r Record) ([]byte, error) {
	var buffer bytes.Buffer

	writer := csv.NewWriter(&buffer)

	for _, m := range []map[string]string{textFields(r.Fields), r.Links} {
		for _, k := range slices.Sorted(maps.Keys(m)) {
			v := m[k]
			v = csvValue(v)

			err := writer.Write([]string{k, v})
			if err != nil {
				return nil, fmt.Errorf("write CSV: %w", err)
			}
		}
	}

	writer.Flush()

	return buffer.Bytes(), writer.Error()
}

func renderHTML(rec Record) ([]byte, error) {
	var buffer bytes.Buffer

	data, err := json.Marshal(rec.Fields)
	if err != nil {
		return nil, fmt.Errorf("render html: %w", err)
	}

	fmt.Fprintf(&buffer, "<h1>%s</h1><pre>%s</pre>", rec.Resource, html.EscapeString(string(data)))

	for _, k := range slices.Sorted(maps.Keys(rec.Links)) {
		fmt.Fprintf(&buffer, `<a rel="nofollow" href="%s">%s</a>`, rec.Links[k], k)
	}

	return buffer.Bytes(), nil
}

func (e *Engine) renderOpenAPI(record Record) ([]byte, error) {
	type object = map[string]any

	paths := object{}
	response := object{"description": "OK"}

	doc := object{
		"openapi": "3.0.3",
		"info":    map[string]string{"title": e.org.Name + " API", "version": "1.0"},
		"paths":   paths,
	}
	if !e.customJSON {
		doc["components"] = object{"schemas": object{"Record": e.recordSchema()}}
		response["content"] = object{fallback: object{"schema": object{"$ref": "#/components/schemas/Record"}}}
	}

	for label, url := range record.Links {
		paths[url] = object{"get": object{"operationId": label, "responses": object{"200": response}}}
	}

	body, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("render OpenAPI: %w", err)
	}

	return body, nil
}

func (e *Engine) recordSchema() map[string]any {
	type object = map[string]any

	const schemaType = "type"

	fields := object{schemaType: "object", "additionalProperties": true}
	links := object{schemaType: "object", "additionalProperties": object{schemaType: "string"}}
	properties := object{"resource": object{schemaType: "string"}, "fields": fields, "links": links}

	switch e.responseProfile {
	case dataProfile:
		properties = object{dataProfile: fields, "links": links}
	case resultProfile:
		properties = object{resultProfile: fields, "navigation": links}
	}

	return object{schemaType: "object", "properties": properties}
}

func csvValue(v string) string {
	if strings.ContainsAny(v[:min(1, len(v))], "=+-@\t\r\n") {
		return "'" + v
	}

	return v
}
