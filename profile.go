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
		return fmt.Errorf("negative journey reuse")
	}

	if e.responseProfile == "" || e.responseProfile == "auto" {
		e.responseProfile = []string{"classic", "data", "result"}[fieldSeed(e.worldSeed, "profile", 0, "shape")%3]
	}

	switch e.responseProfile {
	case "classic":
	case "data", "result":
		render := func(r Record) ([]byte, error) {
			if e.responseProfile == "data" {
				return json.Marshal(map[string]any{"data": r.Fields, "links": r.Links})
			}

			return json.Marshal(map[string]any{"result": r.Fields, "navigation": r.Links})
		}
		if !e.customJSON {
			e.renderers["application/json"] = render
		}

		if !e.customText {
			e.renderers["text/plain"] = render
		}
	default:
		return fmt.Errorf("unknown response profile %q", e.responseProfile)
	}

	if e.warnings != nil {
		for _, msg := range e.Warnings() {
			e.warnings(msg)
		}
	}

	return nil
}

// UnmarshalJSON reads any built-in JSON envelope.
func (r *Record) UnmarshalJSON(raw []byte) error {
	type plain Record

	var v struct {
		plain
		Data       map[string]any
		Result     map[string]any
		Navigation map[string]string
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}

	*r = Record(v.plain)
	if v.Data != nil {
		r.Fields = v.Data
	}

	if v.Result != nil {
		r.Fields = v.Result
		r.Links = v.Navigation
	}

	return nil
}
