package utgard

import (
	"context"
	"net/http"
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
		win    window
		result Investigation
	)

	byID := map[string]int{}
	steps := map[string]bool{}
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(activity, b Activity) int { return activity.Timestamp.Compare(b.Timestamp) })

	for _, activity := range rows {
		if activity.Timestamp.After(at) {
			break
		}

		activity.Offered = slices.Clone(activity.Offered)

		result.Activity = append(result.Activity, activity)
		if at.Sub(activity.Timestamp) < 2*horizon {
			win.prune(activity.Timestamp.Unix())
			win.add(activity, activity.Timestamp.Unix())
		}

		if activity.isJourneyStep() {
			result.advance(activity, byID, steps)
		}
	}

	win.prune(at.Unix())
	result.Summary = win.summarize(id, e.thresholds, at.Unix())

	return result
}

func (activity *Activity) isJourneyStep() bool {
	return activity.Journey != "" && activity.Kind != eventTokenUsed && activity.Method != http.MethodHead &&
		pageResponse(activity.Kind, activity.Status)
}

func (result *Investigation) advance(activity Activity, byID map[string]int, steps map[string]bool) {
	index, found := byID[activity.Journey]
	if !found {
		index = len(result.Journeys)
		byID[activity.Journey] = index
		result.Journeys = append(result.Journeys, Journey{ID: activity.Journey})
	}

	journey := &result.Journeys[index]
	if n := len(journey.Steps); n > 0 {
		journey.Gaps = append(journey.Gaps, activity.Timestamp.Sub(journey.Steps[n-1].Timestamp))
		journey.Duration = activity.Timestamp.Sub(journey.Steps[0].Timestamp)
	}

	if activity.Parent != "" && !steps[activity.Parent] {
		journey.MissingParents++
	}

	steps[activity.Step] = true
	journey.Steps = append(journey.Steps, activity)
}

// Compare returns adjacent fifteen-minute summaries from the same history.
func (e *Engine) Compare(id string, rows []Activity, at time.Time) (ClientSummary, ClientSummary) {
	return e.Replay(id, rows, at.Add(-horizon)).Summary, e.Replay(id, rows, at).Summary
}
