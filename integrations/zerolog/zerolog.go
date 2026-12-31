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
		case "deep_exploration", "rate_limited":
			level = zerolog.WarnLevel
		case "render_failed":
			level = zerolog.ErrorLevel
		}

		l.WithLevel(level).Str("event", v.Kind).Str("scenario", v.Scenario).Str("resource", v.Resource).Str("journey", v.Journey).Uint64("depth", v.Depth).Int("status", v.Status).Str("method", v.Method).Str("budget_reason", v.BudgetReason).Int64("duration_ns", v.Duration.Nanoseconds()).Int("bytes", v.Bytes).Msg("utgard")
	})
}
