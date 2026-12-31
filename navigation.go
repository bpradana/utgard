package utgard

import (
	"context"
	"math"
	"slices"
	"strings"
)

// Interest records decaying counts of available destinations and completed visits.
type Interest struct {
	Offered  float64
	Visited  float64
	Followed float64
	Last     int64
}

func (v Interest) at(now int64) Interest {
	if now-v.Last >= 900 {
		return Interest{Last: now}
	}

	factor := math.Exp2(-float64(max(0, now-v.Last)) / 300)
	v.Offered *= factor
	v.Visited *= factor
	v.Followed *= factor
	v.Last = max(v.Last, now)

	return v
}

func (w *window) learn(a Activity, now int64) {
	if w.Interests == nil {
		w.Interests = map[string]Interest{}
	}

	for _, name := range a.Offered {
		v := w.Interests[name].at(now)
		v.Offered++
		w.Interests[name] = v
	}

	if a.Depth > 0 {
		v := w.Interests[a.Scenario].at(now)

		v.Visited++
		if a.From != a.Scenario {
			v.Followed++
		}

		w.Interests[a.Scenario] = v
	}
}

// NavigationPolicy returns a destination from the supplied enabled candidates.
type NavigationPolicy func([]string, map[string]Interest) string

// WithNavigationPolicy enables custom selection for new journeys.
func WithNavigationPolicy(policy NavigationPolicy) Option {
	return func(e *Engine) {
		e.policy = policy
		e.adaptive = policy != nil
	}
}

func (e *Engine) preference(ctx context.Context, id, entry string) (best, reason string, score float64) {
	if !e.adaptive || id == "" {
		return
	}

	defer func() {
		if recover() != nil {
			best = ""
			reason = ""
			score = 0
		}
	}()

	summary, _, err := e.measure(ctx, id, nil, 0)
	if err != nil || summary.Incomplete {
		return
	}

	spec := e.catalog[entry].Spec

	var choices []string

	for _, dst := range spec.Resources[spec.Entry].Related {
		n, _, _ := strings.Cut(dst, ".")
		if e.enabled[n] && !slices.Contains(choices, n) {
			choices = append(choices, n)
		}
	}

	if len(choices) == 0 {
		return
	}

	if e.policy != nil {
		pick := e.policy(slices.Clone(choices), summary.Feedback)
		if slices.Contains(choices, pick) {
			return pick, "policy", 0
		}

		return
	}

	for _, n := range choices {
		v := summary.Feedback[n]

		weight := (v.Visited + v.Followed) / math.Sqrt(1+v.Offered)
		if summary.Revisits >= 3 && v.Visited == 0 {
			return n, "unvisited", 0
		}

		if weight > score {
			best = n
			score = weight
			reason = "interest"
		}
	}

	return
}
