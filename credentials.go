package utgard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
)

// WithCredentialQueryParams replaces the default api_key parameter.
func WithCredentialQueryParams(names ...string) Option {
	return func(e *Engine) { e.queries = slices.Clone(names) }
}

type tokenOrigin struct {
	Journey  string
	Scenario string
	Route    string
	Client   string
	Issued   time.Time
}

func (e *Engine) candidates(m Metadata) []string {
	var values []string

	add := func(v string) {
		if len(v) == 22 && len(values) < 16 && !slices.Contains(values, v) {
			values = append(values, v)
		}
	}

	if m.Header != nil {
		for _, name := range e.credentials {
			raw := m.Header(name)
			if len(raw) > 4096 {
				continue
			}

			raw = strings.TrimSpace(raw)
			scheme, value, ok := strings.Cut(raw, " ")
			value = strings.TrimSpace(value)

			switch {
			case !ok:
				add(raw)
			case strings.EqualFold(scheme, "Bearer"), strings.EqualFold(scheme, "Token"):
				add(value)
			case strings.EqualFold(scheme, "Basic"):
				b, err := base64.StdEncoding.DecodeString(value)
				if err == nil {
					user, password, ok := strings.Cut(string(b), ":")
					if ok {
						add(user)
						add(password)
					}
				}
			}
		}
	}

	if len(m.RawQuery) > 0 && len(m.RawQuery) <= 8192 && len(e.queries) > 0 {
		q, _ := url.ParseQuery(m.RawQuery)
		for _, name := range e.queries {
			for _, value := range q[name] {
				add(value)
			}
		}
	}

	return values
}

func (e *Engine) checkCredentials(ctx context.Context, m Metadata, id string) Action {
	if len(e.tokens) == 0 {
		return ""
	}

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	for _, token := range e.candidates(m) {
		raw, err := e.origins.Lookup(sub, e.stateKey("token", token))
		if err != nil {
			e.observe(ctx, Event{Kind: "token_store_failed", Timestamp: time.Now().UTC()})
			break
		}

		var origin tokenOrigin
		if raw == "" || json.Unmarshal([]byte(raw), &origin) != nil || origin.Journey == "" {
			continue
		}

		v := Event{Kind: "honeytoken_used", Timestamp: time.Now().UTC(), ClientID: id, OriginRef: origin.Client, Journey: origin.Journey, Scenario: origin.Scenario, Route: origin.Route, CrossClient: id != "" && origin.Client != "" && origin.Client != e.ClientRef(id)}
		e.track(ctx, &v)
		e.observe(ctx, v)

		return e.react(ctx, v)
	}

	return ""
}
