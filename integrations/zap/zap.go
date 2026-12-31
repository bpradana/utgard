// Package zap writes structured Utgard events.
package zap

import (
	"context"

	hp "github.com/bpradana/utgard"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New uses the supplied logger's level and sampling policy.
func New(logger *zap.Logger) hp.Observer {
	return hp.ObserverFunc(func(_ context.Context, event hp.Event) {
		level := zapcore.InfoLevel

		switch event.Kind {
		case "discovery", "expired", "invalid_reference":
			level = zapcore.DebugLevel
		case "deep_exploration", "rate_limited", "honeytoken_used":
			level = zapcore.WarnLevel
		case "render_failed", "state_failed", "link_store_failed", "token_store_failed", "history_failed":
			level = zapcore.ErrorLevel
		}

		if ce := logger.Check(level, "utgard"); ce != nil {
			ce.Write(
				zap.String("event", event.Kind),
				zap.String("scenario", event.Scenario),
				zap.String("resource", event.Resource),
				zap.String("client_ref", event.ClientRef),

				zap.String("step", event.Step),
				zap.String("parent", event.Parent),
				zap.String("edge", event.Edge),
				zap.String("entity_ref", event.EntityRef),

				zap.Bool("incomplete", event.Behavior.Incomplete),
				zap.Bool("history_truncated", event.Behavior.HistoryTruncated),
				zap.Any("signals", event.Signals),
				zap.String("journey", event.Journey),
				zap.Uint64("depth", event.Depth),
				zap.Int("status", event.Status),
				zap.String("method", event.Method),
				zap.String("budget_reason", event.BudgetReason),
				zap.Int64("duration_ns", event.Duration.Nanoseconds()),
				zap.Int("bytes", event.Bytes),
			)
		}
	})
}
