package utgard

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

type bucket struct {
	active  int
	limiter *rate.Limiter
	last    time.Time
}

// WithClientConcurrency bounds simultaneous generators per identified client.
func WithClientConcurrency(n int) Option { return func(e *Engine) { e.parallel = n } }

func (e *Engine) reserve(id string, now time.Time) (*bucket, string) {
	if id == "" {
		return nil, ""
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	e.sweepClients(now)

	client := e.clients[id]
	if client == nil {
		const clientCapacity = 65536
		if len(e.clients) >= clientCapacity {
			return nil, "client_rate"
		}

		client = &bucket{limiter: rate.NewLimiter(rate.Limit(e.rps), e.burst)}
		e.clients[id] = client
	}

	client.last = now

	if client.active >= e.parallel {
		return nil, "client_concurrency"
	}

	if !client.limiter.Allow() {
		return nil, "client_rate"
	}

	client.active++

	return client, ""
}

func (e *Engine) release(client *bucket) {
	if client == nil {
		return
	}

	e.mu.Lock()
	client.active--
	e.mu.Unlock()
}

// Decision controls subsequent requests from a client. Zero means observe only.
type Decision struct {
	Action Action
	TTL    time.Duration
}

// Action selects a temporary response.
type Action string

// Supported temporary actions.
const (
	Throttle       Action = "throttle"
	Reauthenticate Action = "reauthenticate"
	Block          Action = "block"
	Delay          Action = "delay"
)

// WithClientID resolves an opaque identifier. Only trust forwarded headers from verified peers.
func WithClientID(f func(context.Context, Metadata) string) Option {
	return func(e *Engine) { e.resolve = f }
}

// WithOnHit enables application-wide decisions for discoveries, rejected methods and token use.
func WithOnHit(f func(context.Context, Event) Decision) Option { return func(e *Engine) { e.hit = f } }

// WithAllowlist exempts matching identities from active responses.
func WithAllowlist(f func(string) bool) Option { return func(e *Engine) { e.allowed = f } }

// WithHoneytokens enables synthetic api_key fields on the named scenario entries.
func WithHoneytokens(names ...string) Option {
	return func(e *Engine) {
		e.tokens = map[string]bool{}
		for _, n := range names {
			e.tokens[n] = true
		}
	}
}

// WithCredentialHeaders replaces Authorization, Api-Key and X-API-Key for token recognition.
func WithCredentialHeaders(names ...string) Option {
	return func(e *Engine) { e.credentials = slices.Clone(names) }
}

// WithDelayLimit caps requests held by a host-issued Delay decision.
func WithDelayLimit(n int) Option { return func(e *Engine) { e.maxHeld = n } }

func (e *Engine) stateKey(kind, value string) string {
	return fmt.Sprintf("utgard:%s:%x", kind, sha256.Sum256([]byte(e.base+"\x00"+value)))
}

func (e *Engine) credential(s state, id string) string {
	return enc().EncodeToString(sign(e.secret, "credential/"+e.ClientRef(id)+"/"+s.Entry+"/"+s.N))
}

func (e *Engine) issue(ctx context.Context, s state, id string) string {
	if id == "" {
		return ""
	}

	token := e.credential(s, id)

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	origin, err := json.Marshal(tokenOrigin{
		Journey: s.ID, Scenario: s.N, Client: e.ClientRef(id),
		Route: s.Entry, Issued: time.Now().UTC(),
	})
	if err != nil {
		return ""
	}

	_, err = e.origins.LoadOrStore(sub, e.stateKey("token", token), string(origin), e.ttl+7*24*time.Hour)
	if err != nil {
		e.observe(ctx, Event{Kind: "token_store_failed", Timestamp: time.Now().UTC()})

		return ""
	}

	return token
}

func (e *Engine) react(ctx context.Context, event Event) Action {
	defer recoverCallback()

	if e.hit == nil || event.ClientID == "" || e.allowed != nil && e.allowed(event.ClientID) {
		return ""
	}

	decision := e.hit(ctx, event)
	if decision.Action == "" {
		return ""
	}

	if decision.TTL <= 0 {
		decision.TTL = horizon
	}

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	err := e.decisions.Save(sub, e.stateKey("decision", event.ClientID), string(decision.Action), decision.TTL)
	if err != nil {
		e.observe(ctx, Event{Kind: "state_failed", Timestamp: time.Now().UTC()})
	}

	return decision.Action
}

func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait: %w", ctx.Err())
	}
}

func (e *Engine) guard(ctx context.Context, r Request, metadata Metadata, id string) (Response, bool) {
	if e.hit == nil && len(e.tokens) == 0 {
		return Response{}, false
	}

	defer recoverCallback()

	action := e.checkCredentials(ctx, metadata, id)
	if !e.enforce(id) {
		return Response{}, false
	}

	if action == "" {
		sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		value, err := e.decisions.Lookup(sub, e.stateKey("decision", id))
		if err != nil {
			e.observe(ctx, Event{Kind: "state_failed", Timestamp: time.Now().UTC()})

			return Response{}, false
		}

		action = Action(value)
	}

	return e.respondToAction(ctx, r, action)
}

// ClientRef returns an opaque reference for comparing credential origins.
func (e *Engine) ClientRef(id string) string {
	return enc().EncodeToString(sign(e.secret, "origin/"+e.base+"/"+id))
}

func (e *Engine) sweepClients(now time.Time) {
	if !now.Before(e.sweep) {
		for k, b := range e.clients {
			if b.active == 0 && now.Sub(b.last) >= 5*time.Minute {
				delete(e.clients, k)
			}
		}

		e.sweep = now.Add(time.Minute)
	}
}

func (e *Engine) enforce(id string) bool {
	return e.hit != nil && id != "" && (e.allowed == nil || !e.allowed(id))
}

func (e *Engine) respondToAction(ctx context.Context, r Request, action Action) (Response, bool) {
	var out Response

	switch action {
	case Block:
		out = e.response(403)
	case Reauthenticate:
		out = e.response(401)
		ensureChallenge(out.Headers)
	case Throttle:
		out = e.response(429)
		out.Headers["Retry-After"] = "1"
	case Delay:
		return e.delayAction(ctx, r)
	default:
		return Response{}, false
	}

	e.finish(r, &out)

	return out, true
}

func (e *Engine) delayAction(ctx context.Context, r Request) (Response, bool) {
	var out Response

	select {
	case e.held <- struct{}{}:
		defer func() { <-e.held }()
		// Jitter is for scheduling only.
		delay := rand.Int64N(int64(2 * time.Second)) //nolint:gosec // Scheduling jitter carries no secrets.
		if e.wait(ctx, 2*time.Second+time.Duration(delay)) != nil {
			out = e.response(408)
			e.finish(r, &out)

			return out, true
		}
	default:
	}

	return Response{}, false
}

func ensureChallenge(headers map[string]string) {
	const challenge = "WWW-Authenticate"
	for key := range headers {
		if strings.EqualFold(key, challenge) {
			return
		}
	}

	headers[challenge] = "Bearer"
}
