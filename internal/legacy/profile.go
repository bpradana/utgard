package utgard

import (
	"encoding/json"
	"fmt"
)

// WithResponseProfile selects auto, classic, data or result.
func WithResponseProfile(name string) Option { return func(e *Engine) { e.responseProfile = name } }

// WithWarningHandler receives startup diagnostics. Nil disables logging.
func WithWarningHandler(f func(string)) Option { return func(e *Engine) { e.warnings = f } }

// ResponseProfile reports the selected built-in representation.
func (e *Engine) ResponseProfile() string { return e.responseProfile }

// Warnings lists deployment defaults worth reviewing.
func (e *Engine) Warnings() []string {
	var out []string
	if e.domain == "example.invalid" || e.domain == "" {
		out = append(out, "Set WithEmailDomain to a domain you control to replace example.invalid.")
	}

	if e.namespace == "v0/resources" {
		out = append(out, "Reserve a custom continuation path instead of v0/resources.")
	}

	if !e.customJSON {
		out = append(out, "Review the built-in "+e.responseProfile+" response format against your API.")
	}

	return out
}

func (e *Engine) configureProfile() error {
	if e.reuse < 0 {
		return configError("negative journey reuse")
	}

	if e.responseProfile == "" || e.responseProfile == "auto" {
		profiles := [...]string{classicProfile, dataProfile, resultProfile}
		e.responseProfile = profiles[fieldSeed(e.worldSeed, "profile", 0, "shape")%3]
	}

	switch e.responseProfile {
	case classicProfile:
	case dataProfile, resultProfile:
		e.setJSONRenderers()
	default:
		return fmt.Errorf("%w %q", configError("unknown response profile"), e.responseProfile)
	}

	e.emitWarnings()

	return nil
}

// UnmarshalJSON reads any built-in JSON envelope.
func (r *Record) UnmarshalJSON(raw []byte) error {
	type plain Record

	var envelope struct {
		plain

		Data       map[string]any    `json:"data"`
		Result     map[string]any    `json:"result"`
		Navigation map[string]string `json:"navigation"`
	}

	err := json.Unmarshal(raw, &envelope)
	if err != nil {
		return fmt.Errorf("decode record: %w", err)
	}

	*r = Record(envelope.plain)
	if envelope.Data != nil {
		r.Fields = envelope.Data
	}

	if envelope.Result != nil {
		r.Fields = envelope.Result
		r.Links = envelope.Navigation
	}

	return nil
}

func (e *Engine) setJSONRenderers() {
	render := func(r Record) ([]byte, error) {
		if e.responseProfile == dataProfile {
			return json.Marshal(map[string]any{dataProfile: r.Fields, "links": r.Links})
		}

		return json.Marshal(map[string]any{resultProfile: r.Fields, "navigation": r.Links})
	}
	if !e.customJSON {
		e.renderers[fallback] = render
	}

	if !e.customText {
		e.renderers["text/plain"] = render
	}
}

func (e *Engine) emitWarnings() {
	if e.warnings != nil {
		for _, msg := range e.Warnings() {
			e.warnings(msg)
		}
	}
}
