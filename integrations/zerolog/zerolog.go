// Package zerolog writes Utgard events to a Zerolog logger.
package zerolog

import (
	"context"

	"github.com/bpradana/utgard"
	"github.com/rs/zerolog"
)

// New logs critical events as errors, other signals as warnings and ordinary decoy requests as information. The
// logger decides what to keep.
func New(logger zerolog.Logger) utgard.Observer {
	return utgard.ObserverFunc(func(_ context.Context, event utgard.Event) {
		entry := logger.WithLevel(level(event)).
			Time("seen_at", event.Time).
			Str("signal", string(event.Signal)).
			Bool("critical", event.Critical).
			Uint16("decoy", event.Decoy).
			Str("kind", event.Kind).
			Str("method", event.Method).
			Int("status", event.Status).
			Str("client", event.Client).
			Str("operation", event.Operation)

		if event.Key != (utgard.KeyOrigin{}) {
			entry = entry.Stringer("key_origin", event.Key)
		}

		entry.Msg("utgard")
	})
}

func level(event utgard.Event) zerolog.Level {
	switch {
	case event.Critical:
		return zerolog.ErrorLevel
	case event.Signal != "":
		return zerolog.WarnLevel
	default:
		return zerolog.InfoLevel
	}
}
