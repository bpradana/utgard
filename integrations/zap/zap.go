// Package zap writes Utgard events to a Zap logger.
package zap

import (
	"context"

	"github.com/bpradana/utgard"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New logs critical events as errors, other signals as warnings and ordinary decoy requests as information. The
// logger decides what to keep.
func New(logger *zap.Logger) utgard.Observer {
	return utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
		entry := logger.Check(level(event), "utgard")
		if entry == nil {
			return
		}

		fields := []zap.Field{
			zap.Time("seen_at", event.Time),
			zap.String("signal", string(event.Signal)),
			zap.Bool("critical", event.Critical),
			zap.Uint16("decoy", event.Decoy),
			zap.String("kind", event.Kind),
			zap.String("method", event.Method),
			zap.Int("status", event.Status),
			zap.String("client", event.Client),
			zap.String("operation", event.Operation),
		}

		if event.Key != (utgard.KeyOrigin{}) {
			fields = append(fields, zap.Stringer("key_origin", event.Key))
		}

		entry.Write(fields...)
	})
}

func level(event utgard.Event) zapcore.Level {
	switch {
	case event.Critical:
		return zapcore.ErrorLevel
	case event.Signal != "":
		return zapcore.WarnLevel
	default:
		return zapcore.InfoLevel
	}
}
