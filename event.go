package utgard

import (
	"context"
	"fmt"
	"time"
)

// Signal names a detection.
type Signal string

const (
	// SignalDecoyKeyUsed means a client sent a decoy key. It is always critical.
	SignalDecoyKeyUsed Signal = "decoy_key_used"
	// SignalKeyShared means that several clients used the same decoy key. Everyone who opens a record sees the same
	// key, so the clients can be one visitor with several addresses or visitors who do not know each other.
	SignalKeyShared Signal = "key_shared_across_clients"
	// SignalFirstTouch means a client reached a decoy or a trap for the first time in 72 hours.
	SignalFirstTouch Signal = "first_touch"
	// SignalExploration means a client read its third different record.
	SignalExploration Signal = "exploration"
	// SignalNonsenseProbe means a client asked for a path or an ID that no response contains.
	SignalNonsenseProbe Signal = "nonsense_probe"
	// SignalBurst means a client sent 10 decoy requests within 10 seconds.
	SignalBurst Signal = "burst"
	// SignalTrapStarted means a client started a trap.
	SignalTrapStarted Signal = "trap_started"
	// SignalTrapWon means a client won a trap and received a decoy key.
	SignalTrapWon Signal = "trap_won"
	// SignalReleased means that Engine.Release ended the decision for a client. Decide does not receive it.
	SignalReleased Signal = "client_released"
)

// Event describes one observation. A decoy request sends one event without a signal, or with SignalDecoyKeyUsed. Each
// other signal it causes follows as its own event. An event never contains a secret, a key, a body or a query.
type Event struct {
	Time     time.Time
	Signal   Signal // Empty for an ordinary decoy request.
	Critical bool
	Decoy    uint16 // ID of the requested decoy, 0 on a real route and for a trap.
	Kind     string
	Method   string // An HTTP method, or "other" for one that the visitor made up.
	Status   int    // Status the decoy returned, 0 for a trap and when the request went to the real handler.
	Client   string // Result of Config.Identify.
	Key      KeyOrigin
	// Operation is the same for clients that used the same decoy key. It is empty before a client uses one.
	Operation string
}

// KeyOrigin identifies the decoy, the 30-day window and the record that issued a key. It is zero without a key.
type KeyOrigin struct {
	Decoy  uint16
	Window uint32
	Record uint32 // Low 32 bits of the record index.
}

// String returns the decoy, window and record separated by dots. It is not the key.
func (o KeyOrigin) String() string {
	return fmt.Sprintf("%d.%d.%d", o.Decoy, o.Window, o.Record)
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
