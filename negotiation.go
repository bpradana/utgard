package utgard

import (
	"math"
	"mime"
	"strconv"
	"strings"
)

func observedMethod(method string) string {
	switch method {
	case "GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE", "CONNECT", "TRACE":
		return strings.Clone(method)
	}

	return "_OTHER"
}

// Prefer the most specific range for each representation, then quality and wire order.
func (e *Engine) mediaType(accept string) string {
	const fallback = "application/json"
	if accept == "" || len(accept) > 8192 || strings.Count(accept, ",") >= 32 {
		return fallback
	}

	if e.renderers[accept] != nil {
		return accept
	}

	type preference struct {
		quality            float64
		order, specificity int
	}

	matches := map[string]preference{}

	for i, part := range strings.Split(accept, ",") {
		name, params, err := mime.ParseMediaType(part)
		if err != nil {
			continue
		}

		q := 1.0
		if raw, ok := params["q"]; ok {
			q, err = strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(q) || q < 0 || q > 1 {
				continue
			}
		}

		for key := range e.renderers {
			rank := 0

			switch {
			case strings.EqualFold(key, name):
				rank = 3
			case strings.HasSuffix(name, "/*") && strings.HasPrefix(key, strings.TrimSuffix(name, "*")):
				rank = 2
			case name == "*/*":
				rank = 1
			}

			if rank > matches[key].specificity {
				matches[key] = preference{q, i, rank}
			}
		}
	}

	best := ""

	for k, p := range matches {
		if p.quality == 0 {
			continue
		}

		b := matches[best]
		if p.quality > b.quality || p.quality == b.quality && (p.order < b.order || p.order == b.order && (k == fallback || best != fallback && k < best)) {
			best = k
		}
	}

	if best == "" {
		return fallback
	}

	return best
}
