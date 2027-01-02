package utgard

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// switchLifetime is how long a shared store remembers the switch for replicas that start later.
const switchLifetime = 365 * 24 * time.Hour

var (
	errNoDecide = errors.New("the engine has no Decide function, so it enforces nothing")
	errNoClient = errors.New("client is empty")
)

// Release ends the decision for a client. This replica obeys at once. Others that share the Store follow with the
// client's next requests, after at most 10 seconds. An error means that the Store did not confirm, so call it again.
// The client is not exempt: its next signal goes to Decide as usual.
func (e *Engine) Release(ctx context.Context, client string) error {
	if e.detector == nil || e.detector.enforcer == nil {
		return errNoDecide
	}

	if client == "" {
		return errNoClient
	}

	err := e.detector.enforcer.release(ctx, client)

	if e.detector.outbox != nil {
		e.detector.outbox.Send(Event{Time: time.Now().UTC(), Signal: SignalReleased, Client: client}, false)
	}

	return err
}

// SetEnforcement turns Throttle and Block off or on for all clients. This replica obeys at once. Others that share the
// Store follow with their next requests, after at most 10 seconds. An error means that the Store did not confirm, so
// call it again. Decide still runs while enforcement is off, and its decisions that have not expired apply afterwards.
func (e *Engine) SetEnforcement(ctx context.Context, enabled bool) error {
	if e.detector == nil || e.detector.enforcer == nil {
		return errNoDecide
	}

	return e.detector.enforcer.turn(ctx, enabled)
}

func (f *enforcer) release(ctx context.Context, client string) error {
	name := f.name("decision", client)
	text, _ := f.store.get(ctx, name)
	known := parseVerdict(text)

	// The release must outlive the decision, or a replica that still holds the decision would not learn about it.
	until := time.Now().Add(memoryOfClient)
	if known.Until.After(until) {
		until = known.Until
	}

	next := f.set(client, Decision{Action: Observe, Until: until}, known.made)

	return f.store.confirm(ctx, name, next.encode(), time.Until(until))
}

// enforcement is the switch of SetEnforcement. The one that was made last wins.
type enforcement struct {
	off  bool
	made int64
}

func (f *enforcer) turn(ctx context.Context, enabled bool) error {
	name := f.name("enforcement", "")
	text, _ := f.store.get(ctx, name)
	known := parseEnforcement(text)

	f.lock.Lock()
	next := enforcement{off: !enabled, made: after(known.made, f.enforcement.made)}
	f.enforcement = next
	f.lock.Unlock()

	return f.store.confirm(ctx, name, next.encode(), switchLifetime)
}

func (f *enforcer) lookupEnforcement(ctx context.Context) {
	text, _ := f.store.get(ctx, f.name("enforcement", ""))
	found := parseEnforcement(text)

	f.lock.Lock()
	defer f.lock.Unlock()

	if found.made > f.enforcement.made {
		f.enforcement = found
	}
}

func (s enforcement) encode() string {
	return fmt.Sprintf("%t %d", s.off, s.made)
}

// parseEnforcement returns a switch that changes nothing for text it does not understand.
func parseEnforcement(text string) enforcement {
	off, made, _ := strings.Cut(text, " ")

	milliseconds, err := strconv.ParseInt(made, 10, 64)
	if err != nil {
		return enforcement{}
	}

	return enforcement{off: off == "true", made: milliseconds}
}

// after returns the current time in milliseconds, or more if a replica with a fast clock made an earlier choice.
func after(made ...int64) int64 {
	latest := time.Now().UnixMilli()
	for _, earlier := range made {
		latest = max(latest, earlier+1)
	}

	return latest
}
