// Package zerolog writes structured Utgard events.
package zerolog

import (
	"context"

	hp "github.com/bpradana/utgard"
	"github.com/rs/zerolog"
)

// New uses the supplied logger's level and sampling policy.
func New(logger zerolog.Logger) hp.Observer {
	return hp.ObserverFunc(func(_ context.Context, event hp.Event) {
		level := zerolog.InfoLevel

		switch event.Kind {
		case "discovery", "expired", "invalid_reference":
			level = zerolog.DebugLevel
		case "deep_exploration", "rate_limited", "honeytoken_used":
			level = zerolog.WarnLevel
		case "render_failed", "state_failed", "link_store_failed", "token_store_failed", "history_failed":
			level = zerolog.ErrorLevel
		}

		logger.WithLevel(level).
			Str("event", event.Kind).
			Str("scenario", event.Scenario).
			Str("resource", event.Resource).
			Str("client_ref", event.ClientRef).
			Str("step", event.Step).
			Str("parent", event.Parent).
			Str("edge", event.Edge).
			Str("entity_ref", event.EntityRef).
			Bool("incomplete", event.Behavior.Incomplete).
			Bool(
				"history_truncated",
				event.Behavior.HistoryTruncated,
			).
			Interface("signals", event.Signals).
			Str("journey", event.Journey).
			Uint64("depth", event.Depth).
			Int("status", event.Status).
			Str("method", event.Method).
			Str(
				"budget_reason",
				event.BudgetReason,
			).
			Int64(
				"duration_ns",
				event.Duration.Nanoseconds(),
			).
			Int("bytes", event.Bytes).
			Msg("utgard")
	})
}
