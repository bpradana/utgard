package utgard

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// StateStore holds expiring token digests and temporary decisions. Missing keys return an empty value.
type StateStore interface {
	SaveOrigin(context.Context, string, string, time.Duration) error
	Lookup(context.Context, string) (string, error)
	Save(context.Context, string, string, time.Duration) error
}

type item struct {
	value string
	until time.Time
}

type memoryState struct {
	mu    sync.Mutex
	items map[string]item
	sweep time.Time
}

// NewMemoryState returns a process-local store capped at 65536 entries.
func NewMemoryState() StateStore { return &memoryState{items: map[string]item{}} }

func (s *memoryState) Lookup(_ context.Context, key string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v := s.items[key]
	if time.Now().Before(v.until) {
		return v.value, nil
	}

	delete(s.items, key)

	return "", nil
}

func (s *memoryState) Save(_ context.Context, key, value string, ttl time.Duration) error {
	return s.put(key, value, ttl, false)
}

func (s *memoryState) SaveOrigin(_ context.Context, key, value string, ttl time.Duration) error {
	return s.put(key, value, ttl, true)
}

func (s *memoryState) put(key, value string, ttl time.Duration, first bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if !now.Before(s.sweep) {
		for k, v := range s.items {
			if !now.Before(v.until) {
				delete(s.items, k)
			}
		}

		s.sweep = now.Add(time.Minute)
	}

	if first && s.items[key].until.After(now) {
		return nil
	}

	if _, ok := s.items[key]; !ok && len(s.items) >= 65536 {
		return errors.New("state store full")
	}

	s.items[key] = item{value, now.Add(ttl)}

	return nil
}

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

	if !now.Before(e.sweep) {
		for k, b := range e.clients {
			if b.active == 0 && now.Sub(b.last) >= 5*time.Minute {
				delete(e.clients, k)
			}
		}

		e.sweep = now.Add(time.Minute)
	}

	b := e.clients[id]
	if b == nil {
		if len(e.clients) >= 65536 {
			return nil, "client_rate"
		}

		b = &bucket{limiter: rate.NewLimiter(rate.Limit(e.rps), e.burst)}
		e.clients[id] = b
	}

	b.last = now

	if b.active >= e.parallel {
		return nil, "client_concurrency"
	}

	if !b.limiter.Allow() {
		return nil, "client_rate"
	}

	b.active++

	return b, ""
}

func (e *Engine) release(b *bucket) {
	if b == nil {
		return
	}

	e.mu.Lock()
	b.active--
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

// WithOnHit enables application-wide decisions for discoveries and honeytoken use.
func WithOnHit(f func(context.Context, Event) Decision) Option { return func(e *Engine) { e.hit = f } }

// WithAllowlist exempts matching identities from active responses.
func WithAllowlist(f func(string) bool) Option { return func(e *Engine) { e.allowed = f } }

// WithStateStore selects shared token and decision storage.
func WithStateStore(s StateStore) Option { return func(e *Engine) { e.store = s } }

// WithHoneytokens enables synthetic api_key fields on the named scenario entries.
func WithHoneytokens(names ...string) Option {
	return func(e *Engine) {
		e.tokens = map[string]bool{}
		for _, n := range names {
			e.tokens[n] = true
		}
	}
}

// WithCredentialHeaders replaces Authorization and X-API-Key for token recognition.
func WithCredentialHeaders(names ...string) Option {
	return func(e *Engine) { e.credentials = slices.Clone(names) }
}

// WithDelayLimit caps requests held by a host-issued Delay decision.
func WithDelayLimit(n int) Option { return func(e *Engine) { e.maxHeld = n } }

func (e *Engine) identity(ctx context.Context, m Metadata) (id string) {
	defer func() {
		if recover() != nil {
			id = ""
		}
	}()

	id = m.ClientID
	if e.resolve != nil {
		id = e.resolve(ctx, m)
	}

	if id == "" {
		if ip, err := netip.ParseAddr(m.PeerIP); err == nil {
			return enc.EncodeToString(sign(e.secret, "peer/"+ip.Unmap().String()))
		}
	}

	if len(id) > 128 || strings.ContainsAny(id, "\r\n") {
		return ""
	}

	return strings.Clone(id)
}

func (e *Engine) stateKey(kind, value string) string {
	return fmt.Sprintf("utgard:%s:%x", kind, sha256.Sum256([]byte(e.base+"\x00"+value)))
}

func (e *Engine) issue(ctx context.Context, s state, id string) string {
	token := enc.EncodeToString(sign(e.secret, "credential/"+s.ID))

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	origin := s.ID + "/" + s.N
	if id != "" {
		origin += "/" + e.ClientRef(id)
	}

	if err := e.store.SaveOrigin(sub, e.stateKey("token", token), origin, time.Until(time.Unix(s.Exp, 0))+7*24*time.Hour); err != nil {
		return ""
	}

	return token
}

func (e *Engine) react(ctx context.Context, v Event) {
	defer func() { _ = recover() }()

	if e.hit == nil || v.ClientID == "" || e.allowed != nil && e.allowed(v.ClientID) {
		return
	}

	d := e.hit(ctx, v)
	if d.Action == "" {
		return
	}

	if d.TTL <= 0 {
		d.TTL = 15 * time.Minute
	}

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	if err := e.store.Save(sub, e.stateKey("decision", v.ClientID), string(d.Action), d.TTL); err != nil {
		e.observe(ctx, Event{Kind: "state_failed", Timestamp: time.Now().UTC()})
	}
}

func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *Engine) guard(ctx context.Context, r Request, m Metadata, id string) (out Response, ok bool) {
	if e.hit == nil && len(e.tokens) == 0 {
		return
	}

	defer func() {
		if recover() != nil {
			out = Response{}
			ok = false
		}
	}()

	sub, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	if len(e.tokens) > 0 && m.Header != nil {
		for _, name := range e.credentials {
			raw := m.Header(name)
			if len(raw) > 7 && strings.EqualFold(raw[:7], "Bearer ") {
				raw = raw[7:]
			}

			if len(raw) != 22 {
				continue
			}

			origin, err := e.store.Lookup(sub, e.stateKey("token", raw))

			journey, scenario, found := strings.Cut(origin, "/")
			if err == nil && found {
				scenario, ref, _ := strings.Cut(scenario, "/")
				v := Event{CrossClient: ref != "" && id != "" && ref != e.ClientRef(id), OriginRef: ref, Kind: "honeytoken_used", Timestamp: time.Now().UTC(), ClientID: id, Journey: journey, Scenario: scenario}
				e.track(ctx, &v)
				e.observe(ctx, v)
				e.react(ctx, v)

				break
			}
		}
	}

	if e.hit == nil || id == "" || e.allowed != nil && e.allowed(id) {
		return
	}

	value, err := e.store.Lookup(sub, e.stateKey("decision", id))
	if err != nil {
		return
	}

	switch Action(value) {
	case Block:
		out = e.response(403)
	case Reauthenticate:
		out = e.response(401)
	case Throttle:
		out = e.response(429)
		out.Headers["Retry-After"] = "1"
	case Delay:
		select {
		case e.held <- struct{}{}:
			defer func() { <-e.held }()
			// Jitter is for scheduling only.
			if e.wait(ctx, 2*time.Second+time.Duration(rand.Int64N(int64(2*time.Second)))) != nil { //nolint:gosec // Scheduling jitter carries no secrets.
				return e.response(408), true
			}
		default:
		}

		return
	default:
		return
	}

	e.finish(r, &out)

	return out, true
}

// ClientRef returns an opaque reference for comparing credential origins.
func (e *Engine) ClientRef(id string) string {
	return enc.EncodeToString(sign(e.secret, "origin/"+e.base+"/"+id))
}
