package utgard

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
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

	lock    sync.Mutex
	active  *track.LRU[standing]
	checked *track.LRU[time.Time] // Separate, so ordinary clients cannot evict a decision.
}

type standing struct {
	decision Decision
	limiter  *rate.Limiter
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

	current, found := f.active.Get(client)

	switch {
	case !found || !current.decision.enforces(now):
		f.requestLookup(client, now)

		return 0
	case current.decision.Action == Block:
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

	f.set(event.Client, decision)
	f.store.put(ctx, f.name("decision", event.Client), decision.encode(), time.Until(decision.Until))
}

func (f *enforcer) lookup(ctx context.Context, client string) {
	text, found := f.store.get(ctx, f.name("decision", client))
	decision := parseDecision(text)

	if found && decision.enforces(time.Now()) {
		f.set(client, decision)
	}
}

func (f *enforcer) set(client string, decision Decision) {
	f.lock.Lock()
	defer f.lock.Unlock()

	// A client keeps its budget, which refills with time only. Otherwise every new signal would allow another burst.
	current, known := f.active.Get(client)
	if !known {
		current.limiter = rate.NewLimiter(rate.Every(time.Second), throttleBurst)
	}

	current.decision = decision
	f.active.Put(client, current)
}

func (d Decision) encode() string {
	return fmt.Sprintf("%d %d", d.Action, d.Until.UnixMilli())
}

// parseDecision returns a decision that enforces nothing for text it does not understand.
func parseDecision(text string) Decision {
	action, until, _ := strings.Cut(text, " ")

	kind, err := strconv.ParseUint(action, 10, 8)
	if err != nil {
		return Decision{}
	}

	milliseconds, err := strconv.ParseInt(until, 10, 64)
	if err != nil {
		return Decision{}
	}

	return Decision{Action: Action(kind), Until: time.UnixMilli(milliseconds)}
}
