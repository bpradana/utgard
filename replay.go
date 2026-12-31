package utgard

import (
	"context"
	"slices"
	"time"
)

// Journey preserves branches. A step can have several children or be replayed.
type Journey struct {
	ID             string
	Steps          []Activity
	Duration       time.Duration
	Gaps           []time.Duration
	MissingParents int
}

// Investigation pairs retained paths with the independent live summary.
type Investigation struct {
	Summary  ClientSummary
	Journeys []Journey
	Activity []Activity
}

// Investigate reconstructs the available paths for one host identity.
func (e *Engine) Investigate(ctx context.Context, id string) (Investigation, error) {
	rows, err := e.ClientHistory(ctx, id, 0)
	report := e.Replay(id, rows, e.now())
	summary, _, measureErr := e.measure(ctx, id, nil, recentCount(rows, e.now()))
	report.Summary = summary

	report.Summary.Incomplete = summary.Incomplete || err != nil
	if err != nil {
		return report, err
	}

	return report, measureErr
}

// Replay projects retained events up to at without changing live state or invoking policy.
func (e *Engine) Replay(id string, rows []Activity, at time.Time) Investigation {
	var (
		w      window
		result Investigation
	)

	byID := map[string]int{}
	steps := map[string]bool{}
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b Activity) int { return a.Timestamp.Compare(b.Timestamp) })

	for _, a := range rows {
		if a.Timestamp.After(at) {
			break
		}

		a.Offered = slices.Clone(a.Offered)

		result.Activity = append(result.Activity, a)
		if at.Sub(a.Timestamp) < 2*horizon {
			w.prune(a.Timestamp.Unix())
			w.add(a, a.Timestamp.Unix())
		}

		if a.Journey == "" || a.Kind == "honeytoken_used" || a.Method == "HEAD" || a.Status != 200 {
			continue
		}

		index, found := byID[a.Journey]
		if !found {
			index = len(result.Journeys)
			byID[a.Journey] = index
			result.Journeys = append(result.Journeys, Journey{ID: a.Journey})
		}

		j := &result.Journeys[index]
		if n := len(j.Steps); n > 0 {
			j.Gaps = append(j.Gaps, a.Timestamp.Sub(j.Steps[n-1].Timestamp))
			j.Duration = a.Timestamp.Sub(j.Steps[0].Timestamp)
		}

		if a.Parent != "" && !steps[a.Parent] {
			j.MissingParents++
		}

		steps[a.Step] = true
		j.Steps = append(j.Steps, a)
	}

	w.prune(at.Unix())
	result.Summary = w.summarize(id, e.thresholds, at.Unix())

	return result
}

// Compare returns adjacent fifteen-minute summaries from the same history.
func (e *Engine) Compare(id string, rows []Activity, at time.Time) (previous, current ClientSummary) {
	return e.Replay(id, rows, at.Add(-horizon)).Summary, e.Replay(id, rows, at).Summary
}
