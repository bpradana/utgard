// Package zerolog writes structured Utgard events.
package zerolog

import (
	"context"

	hp "github.com/bpradana/utgard"
	"github.com/rs/zerolog"
)

// New uses the supplied logger's level and sampling policy.
func New(l zerolog.Logger) hp.Observer {
	return hp.ObserverFunc(func(_ context.Context, v hp.Event) {
		level := zerolog.InfoLevel

		switch v.Kind {
		case "discovery", "expired", "invalid_reference":
			level = zerolog.DebugLevel
		case "deep_exploration", "rate_limited", "honeytoken_used":
			level = zerolog.WarnLevel
		case "render_failed", "state_failed":
			level = zerolog.ErrorLevel
		}

		l.WithLevel(level).Str("event", v.Kind).Str("scenario", v.Scenario).Str("resource", v.Resource).
			Str("client_ref", v.ClientRef).Str("step", v.Step).Str("parent", v.Parent).Str("edge", v.Edge).Str("entity_ref", v.EntityRef).
			Bool("incomplete", v.Behavior.Incomplete).Bool("history_truncated", v.Behavior.HistoryTruncated).Interface("signals", v.Signals).Str("journey", v.Journey).Uint64("depth", v.Depth).Int("status", v.Status).Str("method", v.Method).Str("budget_reason", v.BudgetReason).Int64("duration_ns", v.Duration.Nanoseconds()).Int("bytes", v.Bytes).Msg("utgard")
	})
}
