package utgard

import (
	"context"
	"math"
	"slices"
	"strings"
)

// Interest records decaying counts of available destinations and completed visits.
type Interest struct {
	Offered  float64 `json:"Offered"`
	Visited  float64 `json:"Visited"`
	Followed float64 `json:"Followed"`
	Last     int64   `json:"Last"`
}

func (v Interest) at(now int64) Interest {
	const staleSeconds = 900
	if now-v.Last >= staleSeconds {
		return Interest{Last: now}
	}

	factor := math.Exp2(-float64(max(0, now-v.Last)) / 300)
	v.Offered *= factor
	v.Visited *= factor
	v.Followed *= factor
	v.Last = max(v.Last, now)

	return v
}

func (w *window) learn(activity Activity, now int64) {
	if w.Interests == nil {
		w.Interests = map[string]Interest{}
	}

	for _, name := range activity.Offered {
		v := w.Interests[name].at(now)
		v.Offered++
		w.Interests[name] = v
	}

	if activity.Depth > 0 {
		interest := w.Interests[activity.Scenario].at(now)

		interest.Visited++
		if activity.From != activity.Scenario {
			interest.Followed++
		}

		w.Interests[activity.Scenario] = interest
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

func (e *Engine) preference(ctx context.Context, id, entry string) (string, string, float64) {
	if !e.adaptive || id == "" {
		return "", "", 0
	}

	defer recoverCallback()

	summary, _, err := e.measure(ctx, id, nil, 0)
	if err != nil || summary.Incomplete {
		return "", "", 0
	}

	return e.choosePreference(e.destinations(entry), summary)
}

func (e *Engine) choosePreference(choices []string, summary ClientSummary) (string, string, float64) {
	if len(choices) == 0 {
		return "", "", 0
	}

	if e.policy != nil {
		pick := e.policy(slices.Clone(choices), summary.Feedback)
		if slices.Contains(choices, pick) {
			return pick, "policy", 0
		}

		return "", "", 0
	}

	return weightedChoice(choices, summary)
}

func (e *Engine) destinations(entry string) []string {
	spec := e.catalog[entry].Spec

	var choices []string

	for _, dst := range spec.Resources[spec.Entry].Related {
		n, _, _ := strings.Cut(dst, ".")
		if e.enabled[n] && !slices.Contains(choices, n) {
			choices = append(choices, n)
		}
	}

	return choices
}

func weightedChoice(choices []string, summary ClientSummary) (string, string, float64) {
	var (
		best, reason string
		score        float64
	)

	for _, scenario := range choices {
		v := summary.Feedback[scenario]

		weight := (v.Visited + v.Followed) / math.Sqrt(1+v.Offered)
		if summary.Revisits >= 3 && v.Visited == 0 {
			return scenario, "unvisited", 0
		}

		if weight > score {
			best = scenario
			score = weight
			reason = "interest"
		}
	}

	return best, reason, score
}
