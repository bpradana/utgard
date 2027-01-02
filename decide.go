package utgard

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/bpradana/utgard/internal/queue"
	"github.com/bpradana/utgard/internal/track"
)

const (
	throttleBurst  = 5
	lookupInterval = 10 * time.Second
	lookupQueue    = 1024
	// enforcementLookup asks for the switch instead of a client. An empty client never has a decision.
	enforcementLookup = ""
)

// Action is what the engine does with a client's requests, including those to real routes.
type Action uint8

const (
	// Observe changes nothing.
	Observe Action = iota
	// Throttle lets 5 requests pass at once and then one a second. Others get the profile's 429.
	Throttle
	// Block answers every request with the profile's 403.
	Block
)

// Decision is an action with an expiry. The engine ignores Throttle and Block without a future Until. A new Throttle or
// Block replaces the previous one. A client that is throttled again keeps what is left of its budget.
type Decision struct {
	Action Action
	Until  time.Time
}

func (d Decision) enforces(now time.Time) bool {
	return (d.Action == Throttle || d.Action == Block) && now.Before(d.Until)
}

// enforcer holds the active decisions. Requests read only local memory. With a shared store, a second goroutine looks
// up decisions of other replicas, so a decision reaches them after the client's next request.
type enforcer struct {
	choose  func(context.Context, Event) Decision
	store   *fallbackStore
	name    func(kind, value string) string
	lookups *queue.Queue[string] // Nil without a shared store.

	lock        sync.Mutex
	enforcement enforcement
	asked       time.Time // The last lookup of enforcement.
	active      *track.LRU[standing]
	checked     *track.LRU[time.Time] // Separate, so ordinary clients cannot evict a decision.
}

// verdict is a decision and the time in milliseconds when it was made. The one that was made last wins.
type verdict struct {
	Decision

	made int64
}

type standing struct {
	verdict

	limiter *rate.Limiter
}

func newEnforcer(cfg Config, clients int, store *fallbackStore, name func(kind, value string) string) *enforcer {
	created := &enforcer{
		choose:  cfg.Decide,
		store:   store,
		name:    name,
		active:  track.NewLRU[standing](clients),
		checked: track.NewLRU[time.Time](clients),
	}

	if cfg.Store != nil {
		created.lookups = queue.New(lookupQueue, created.lookup)
	}

	return created
}

func (f *enforcer) close(ctx context.Context) error {
	if f.lookups == nil {
		return nil
	}

	err := f.lookups.Close(ctx)
	if err != nil {
		return fmt.Errorf("stop decision lookups: %w", err)
	}

	return nil
}

// refusal returns 403, 429 or 0 for a client's next request.
func (f *enforcer) refusal(client string) int {
	if client == "" {
		return 0
	}

	now := time.Now()

	f.lock.Lock()
	defer f.lock.Unlock()

	f.requestLookup(client, now)

	current, found := f.active.Get(client)

	switch {
	case f.enforcement.off || !found || !current.enforces(now):
		return 0
	case current.Action == Block:
		return http.StatusForbidden
	case !current.limiter.AllowN(now, 1):
		return http.StatusTooManyRequests
	default:
		return 0
	}
}

func (f *enforcer) requestLookup(client string, now time.Time) {
	if f.lookups == nil {
		return
	}

	if now.Sub(f.asked) >= lookupInterval {
		f.asked = now
		f.lookups.Send(enforcementLookup, true)
	}

	last, found := f.checked.Get(client)
	if !found || now.Sub(last) >= lookupInterval {
		f.checked.Put(client, now)
		f.lookups.Send(client, false)
	}
}

func (f *enforcer) decide(ctx context.Context, event Event) {
	defer ignorePanic()

	decision := f.choose(ctx, event)
	if !decision.enforces(time.Now()) {
		return
	}

	next := f.set(event.Client, decision, 0)
	f.store.put(ctx, f.name("decision", event.Client), next.encode(), time.Until(decision.Until))
}

func (f *enforcer) lookup(ctx context.Context, client string) {
	if client == enforcementLookup {
		f.lookupEnforcement(ctx)

		return
	}

	text, _ := f.store.get(ctx, f.name("decision", client))
	found := parseVerdict(text)

	f.lock.Lock()
	defer f.lock.Unlock()

	current, _ := f.active.Get(client)
	if found.made > current.made {
		f.replace(client, found)
	}
}

// set replaces a decision that was made here or, at the time known, by another replica.
func (f *enforcer) set(client string, decision Decision, known int64) verdict {
	f.lock.Lock()
	defer f.lock.Unlock()

	current, _ := f.active.Get(client)
	next := verdict{Decision: decision, made: after(known, current.made)}
	f.replace(client, next)

	return next
}

// replace needs the lock.
func (f *enforcer) replace(client string, next verdict) {
	// A client keeps its budget, which refills with time only. Otherwise every new signal would allow another burst.
	current, known := f.active.Get(client)
	if !known {
		current.limiter = rate.NewLimiter(rate.Every(time.Second), throttleBurst)
	}

	current.verdict = next
	f.active.Put(client, current)
}

func (v verdict) encode() string {
	return fmt.Sprintf("%d %d %d", v.Action, v.Until.UnixMilli(), v.made)
}

// parseVerdict returns a verdict that changes nothing for text it does not understand.
func parseVerdict(text string) verdict {
	var (
		action      uint8
		until, made int64
	)

	_, err := fmt.Sscanf(text, "%d %d %d", &action, &until, &made)
	if err != nil {
		return verdict{}
	}

	return verdict{Decision: Decision{Action: Action(action), Until: time.UnixMilli(until)}, made: made}
}
