package utgard

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/bpradana/utgard/internal/queue"
	"github.com/bpradana/utgard/internal/subkey"
	"github.com/bpradana/utgard/internal/track"
)

const (
	defaultQueuedEvents = 1024
	defaultClients      = 65536
	entriesPerClient    = 6 // At most this many sets and values are alive for one client.

	// memoryOfClient outlives a visitor who returns after one or two days.
	memoryOfClient = 72 * time.Hour
	// memoryOfKey covers the two windows in which a key unlocks a decoy.
	memoryOfKey = 60 * 24 * time.Hour

	explorationRecords = 3
	burstRequests      = 10
	burstWindow        = 10 * time.Second
	sharedKeyClients   = 2

	hashLength = 16
)

// observation is what one request tells the detector. Record and nonsense do not leave the engine.
type observation struct {
	event    Event
	touch    bool   // The request reached a decoy or a trap.
	record   string // The fictional record that was read, if any.
	nonsense bool   // The path cannot come from a response.
	number   uint64 // Distinguishes requests of this engine.
}

// detector turns observations into events. Requests only send to inbox, so the store, Decide and the observer cannot
// delay them. Two queues keep a slow observer from delaying decisions.
type detector struct {
	inbox    *queue.Queue[observation]
	outbox   *queue.Queue[Event] // Nil without an observer.
	store    *fallbackStore
	enforcer *enforcer // Nil without Decide.
	key      []byte
	engineID string
}

func newDetector(cfg Config) (*detector, error) {
	key, err := subkey.Derive(cfg.Secret, "utgard/v1/track")
	if err != nil {
		return nil, fmt.Errorf("prepare tracking: %w", err)
	}

	clients := orDefault(cfg.Limits.Clients, defaultClients)
	events := orDefault(cfg.Limits.Events, defaultQueuedEvents)
	found := &detector{
		store:    &fallbackStore{local: track.NewMemory(clients * entriesPerClient), shared: cfg.Store},
		key:      key,
		engineID: strconv.FormatInt(time.Now().UnixNano(), 36),
	}

	if cfg.Decide != nil {
		found.enforcer = newEnforcer(cfg, clients, found.store, found.name)
	}

	if cfg.Observer != nil {
		found.outbox = queue.New(events, cfg.Observer.Observe)
	}

	found.inbox = queue.New(events, found.process)

	return found, nil
}

func orDefault(value, fallback int) int {
	if value == 0 {
		return fallback
	}

	return value
}

func (d *detector) stats() Stats {
	dropped, critical := d.inbox.Dropped()

	if d.outbox != nil {
		late, lateCritical := d.outbox.Dropped()
		dropped, critical = dropped+late, critical+lateCritical
	}

	return Stats{DroppedEvents: dropped, DroppedCritical: critical, Degraded: d.store.degraded.Load()}
}

// close stops the queues in the order in which events pass through them.
func (d *detector) close(ctx context.Context) error {
	err := d.inbox.Close(ctx)

	if d.outbox != nil {
		err = errors.Join(err, d.outbox.Close(ctx))
	}

	if d.enforcer != nil {
		err = errors.Join(err, d.enforcer.close(ctx))
	}

	return err
}

func (d *detector) process(ctx context.Context, seen observation) {
	event := seen.event
	if event.Client == "" {
		d.deliver(ctx, event)

		return
	}

	event.Operation = d.operation(ctx, event)
	d.deliver(ctx, event)

	for _, signal := range d.signals(ctx, seen) {
		event.Signal, event.Critical = signal, false // Only the use of a key is proof.
		d.deliver(ctx, event)
	}
}

func (d *detector) deliver(ctx context.Context, event Event) {
	if d.enforcer != nil && event.Signal != "" && event.Client != "" {
		d.enforcer.decide(ctx, event)
	}

	if d.outbox != nil {
		d.outbox.Send(event, event.Critical)
	}
}

// signals returns what this request adds to earlier ones of the same client.
func (d *detector) signals(ctx context.Context, seen observation) []Signal {
	var found []Signal

	client := seen.event.Client

	if seen.touch {
		found = d.touchSignals(ctx, seen)
	}

	if seen.event.Key != (KeyOrigin{}) {
		size, added := d.store.add(ctx, d.name("key", seen.event.Key.String()), d.name("client", client), memoryOfKey)
		if added && size >= sharedKeyClients {
			found = append(found, SignalKeyShared)
		}
	}

	return found
}

func (d *detector) touchSignals(ctx context.Context, seen observation) []Signal {
	var found []Signal

	client := seen.event.Client
	check := func(signal Signal, set, member string, ttl time.Duration, threshold int) {
		size, added := d.store.add(ctx, set, member, ttl)
		if added && size == threshold {
			found = append(found, signal)
		}
	}

	check(SignalFirstTouch, d.name("touch", client), "1", memoryOfClient, 1)

	if seen.nonsense {
		check(SignalNonsenseProbe, d.name("nonsense", client), "1", memoryOfClient, 1)
	}

	if seen.record != "" {
		check(SignalExploration, d.name("records", client), d.name("record", seen.record), memoryOfClient,
			explorationRecords)
	}

	window := strconv.FormatInt(seen.event.Time.UnixNano()/int64(burstWindow), 10)
	request := d.engineID + "." + strconv.FormatUint(seen.number, 36)
	check(SignalBurst, d.name("burst", window+" "+client), request, 2*burstWindow, burstRequests)

	return found
}

// operation returns the first decoy key that connects this client to others. Clients that used one key share it.
func (d *detector) operation(ctx context.Context, event Event) string {
	clientName := d.name("operation of client", event.Client)
	operation, known := d.store.get(ctx, clientName)

	if event.Key == (KeyOrigin{}) {
		return operation
	}

	keyName := d.name("operation of key", event.Key.String())

	byKey, used := d.store.get(ctx, keyName)
	switch {
	case used:
		operation = byKey
	case !known:
		operation = event.Key.String()
	}

	d.store.put(ctx, clientName, operation, memoryOfKey)
	d.store.put(ctx, keyName, operation, memoryOfKey)

	return operation
}

// name hides client references from the store and separates the kinds of entries.
func (d *detector) name(kind, value string) string {
	mac := hmac.New(sha256.New, d.key)
	mac.Write([]byte(kind + "\x00" + value))

	return hex.EncodeToString(mac.Sum(nil)[:hashLength])
}
