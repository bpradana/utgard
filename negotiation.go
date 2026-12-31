package utgard

import (
	"math"
	"mime"
	"strconv"
	"strings"
)

func observedMethod(method string) string {
	switch method {
	case "GET", methodHead, "OPTIONS", "POST", "PUT", "PATCH", "DELETE", "CONNECT", "TRACE":
		return strings.Clone(method)
	}

	return "_OTHER"
}

// Prefer the most specific range for each representation, then quality and wire order.
func (e *Engine) mediaType(accept string) string {
	if accept == "" || len(accept) > 8192 || strings.Count(accept, ",") >= 32 {
		return fallback
	}

	if e.renderers[accept] != nil {
		return accept
	}

	matches := map[string]preference{}

	e.rankMedia(accept, matches)

	return bestMedia(matches)
}

func bestMedia(matches map[string]preference) string {
	best := ""
	for k, p := range matches {
		if p.quality > 0 && p.preferred(k, best, matches[best]) {
			best = k
		}
	}

	if best == "" {
		return fallback
	}

	return best
}

const fallback = "application/json"

type preference struct {
	quality            float64
	order, specificity int
}

func parsePreference(part string) (string, float64, bool) {
	name, params, err := mime.ParseMediaType(part)
	if err != nil {
		return "", 0, false
	}

	quality := 1.0
	if raw, ok := params["q"]; ok {
		quality, err = strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(quality) || quality < 0 || quality > 1 {
			return "", 0, false
		}
	}

	return name, quality, true
}

func mediaRank(name, key string) int {
	rank := 0

	switch {
	case strings.EqualFold(key, name):
		rank = 3
	case strings.HasSuffix(name, "/*") && strings.HasPrefix(key, strings.TrimSuffix(name, "*")):
		rank = 2
	case name == "*/*":
		rank = 1
	}

	return rank
}

func (p preference) preferred(key, best string, current preference) bool {
	if p.quality != current.quality {
		return p.quality > current.quality
	}

	if p.order != current.order {
		return p.order < current.order
	}

	return key == fallback || best != fallback && key < best
}

func (e *Engine) rankMedia(accept string, matches map[string]preference) {
	for order, part := range strings.Split(accept, ",") {
		name, quality, ok := parsePreference(part)
		if !ok {
			continue
		}

		for key := range e.renderers {
			rank := mediaRank(name, key)
			if rank > matches[key].specificity {
				matches[key] = preference{quality, order, rank}
			}
		}
	}
}
