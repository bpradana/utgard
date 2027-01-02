package utgard

import (
	"context"
	"time"
)

// Signal names a detection.
type Signal string

// SignalDecoyKeyUsed means a visitor sent a decoy key. It is always critical.
const SignalDecoyKeyUsed Signal = "decoy_key_used"

// Event describes one observation. It never contains a secret, a key, a body or a query.
type Event struct {
	Time     time.Time
	Signal   Signal // Empty for an ordinary decoy request.
	Critical bool
	Decoy    uint16 // ID of the requested decoy, 0 on a real route.
	Kind     string
	Method   string
	Status   int    // Status the decoy returned, 0 when the request went to the real handler.
	Client   string // Result of Config.Identify.
	Key      KeyOrigin
}

// KeyOrigin identifies the decoy, the 30-day window and the record that issued a key. It is zero without a key.
type KeyOrigin struct {
	Decoy  uint16
	Window uint32
	Record uint32 // Low 32 bits of the record index.
}

// Observer receives events one at a time, outside the request. The context ends when Close gives up waiting.
type Observer interface {
	Observe(ctx context.Context, event Event)
}

// ObserverFunc adapts a function to Observer.
type ObserverFunc func(context.Context, Event)

// Observe calls f.
func (f ObserverFunc) Observe(ctx context.Context, event Event) {
	f(ctx, event)
}
