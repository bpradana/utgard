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
	Journey  string    `json:"Journey"`
	Scenario string    `json:"Scenario"`
	Route    string    `json:"Route"`
	Client   string    `json:"Client"`
	Issued   time.Time `json:"Issued"`
}

func (e *Engine) candidates(metadata Metadata) []string {
	var values []string

	add := func(v string) {
		if len(v) == 22 && len(values) < 16 && !slices.Contains(values, v) {
			values = append(values, v)
		}
	}

	if metadata.Header != nil {
		for _, name := range e.credentials {
			addHeader(metadata.Header(name), add)
		}
	}

	e.addQuery(metadata.RawQuery, add)

	return values
}

func (e *Engine) checkCredentials(ctx context.Context, metadata Metadata, id string) Action {
	if len(e.tokens) == 0 {
		return ""
	}

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	for _, token := range e.candidates(metadata) {
		raw, err := e.origins.Lookup(sub, e.stateKey("token", token))
		if err != nil {
			e.observe(ctx, Event{Kind: "token_store_failed", Timestamp: e.now().UTC()})

			break
		}

		var origin tokenOrigin
		if raw == "" || json.Unmarshal([]byte(raw), &origin) != nil || origin.Journey == "" {
			continue
		}

		v := e.credentialEvent(id, origin)
		e.track(ctx, &v)
		e.observe(ctx, v)

		return e.react(ctx, v)
	}

	return ""
}

func addHeader(raw string, add func(string)) {
	const maxHeaderBytes = 4096
	if len(raw) > maxHeaderBytes {
		return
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

func (e *Engine) addQuery(raw string, add func(string)) {
	if len(raw) == 0 || len(raw) > 8192 || len(e.queries) == 0 {
		return
	}

	query, err := url.ParseQuery(raw)
	if err != nil && len(query) == 0 {
		return
	}

	for _, name := range e.queries {
		for _, value := range query[name] {
			add(value)
		}
	}
}

func (e *Engine) credentialEvent(id string, origin tokenOrigin) Event {
	return Event{
		Kind:        eventTokenUsed,
		Timestamp:   e.now().UTC(),
		ClientID:    id,
		OriginRef:   origin.Client,
		Journey:     origin.Journey,
		Scenario:    origin.Scenario,
		Route:       origin.Route,
		CrossClient: id != "" && origin.Client != "" && origin.Client != e.ClientRef(id),
	}
}
