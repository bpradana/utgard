// Package zap writes structured Utgard events.
package zap

import (
	"context"

	hp "github.com/bpradana/utgard"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New uses the supplied logger's level and sampling policy.
func New(l *zap.Logger) hp.Observer {
	return hp.ObserverFunc(func(_ context.Context, v hp.Event) {
		level := zapcore.InfoLevel

		switch v.Kind {
		case "discovery", "expired", "invalid_reference":
			level = zapcore.DebugLevel
		case "deep_exploration", "rate_limited", "honeytoken_used":
			level = zapcore.WarnLevel
		case "render_failed", "state_failed":
			level = zapcore.ErrorLevel
		}

		if ce := l.Check(level, "utgard"); ce != nil {
			ce.Write(zap.String("event", v.Kind), zap.String("scenario", v.Scenario), zap.String("resource", v.Resource), zap.String("client_ref", v.ClientRef),
				zap.String("step", v.Step), zap.String("parent", v.Parent), zap.String("edge", v.Edge), zap.String("entity_ref", v.EntityRef),
				zap.Bool("incomplete", v.Behavior.Incomplete), zap.Bool("history_truncated", v.Behavior.HistoryTruncated), zap.Any("signals", v.Signals), zap.String("journey", v.Journey), zap.Uint64("depth", v.Depth), zap.Int("status", v.Status), zap.String("method", v.Method), zap.String("budget_reason", v.BudgetReason), zap.Int64("duration_ns", v.Duration.Nanoseconds()), zap.Int("bytes", v.Bytes))
		}
	})
}
