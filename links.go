package utgard

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// WithStatelessLinks embeds encrypted state in URLs instead of storing short references.
func WithStatelessLinks(enabled bool) Option { return func(e *Engine) { e.stateless = enabled } }

// WithJourneyReuse sets the fixed entry reuse interval. Zero disables reuse.
func WithJourneyReuse(d time.Duration) Option { return func(e *Engine) { e.reuse = d } }

func (e *Engine) retain(ctx context.Context, key string, s state, ttl time.Duration) (state, bool) {
	if ttl <= 0 {
		return state{}, false
	}

	data, err := json.Marshal(s)
	if err != nil {
		return state{}, false
	}

	sealed := e.keys[0].Seal(nil, nil, data, []byte(key)) //nolint:gosec // NewGCMWithRandomNonce generates the nonce.

	stored, err := e.links.LoadOrStore(ctx, key, string(sealed), ttl)
	if err != nil {
		return state{}, false
	}

	if stored == string(sealed) {
		return s, true
	}

	return e.openStored(key, stored)
}

func (e *Engine) openStored(key, stored string) (state, bool) {
	for _, aead := range e.keys {
		data, err := aead.Open(nil, nil, []byte(stored), []byte(key))

		var s state
		if err == nil && json.Unmarshal(data, &s) == nil && e.enabled[s.N] && s.V == e.catalog[s.N].revision {
			_, ok := e.catalog[s.N].Spec.Resources[s.R]

			return s, ok
		}
	}

	return state{}, false
}

func (e *Engine) resolveLink(ctx context.Context, ref string) (state, bool, error) {
	if e.stateless {
		s, ok := e.decode(ref)

		return s, ok, nil
	}

	if len(ref) != 22 || strings.ContainsAny(ref, "\r\n") {
		return state{}, false, nil
	}

	key := e.stateKey("link", e.prefix+ref)

	raw, err := e.links.Lookup(ctx, key)
	if err != nil {
		return state{}, false, fmt.Errorf("lookup link: %w", err)
	}

	if raw == "" {
		return state{}, false, nil
	}

	s, ok := e.openStored(key, raw)

	return s, ok, nil
}

func (e *Engine) shortLink(ctx context.Context, s state) string {
	s.Depth++
	s.V = e.catalog[s.N].revision

	data, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	// The random journey ID and complete branch state give each edge a stable opaque handle.
	ref := enc().EncodeToString(sign(e.secret, "link/"+e.prefix+string(data)))

	key := e.stateKey("link", e.prefix+ref)
	if _, ok := e.retain(ctx, key, s, time.Until(time.Unix(s.Exp, 0))); !ok {
		return ""
	}

	return e.prefix + ref
}

// StoreEvictions reports local FIFO evictions since startup.
func (e *Engine) StoreEvictions() (uint64, uint64) {
	var tokens, links uint64
	if s, ok := e.origins.(*memoryState); ok {
		tokens = s.count()
	}

	if s, ok := e.links.(*memoryState); ok {
		links = s.count()
	}

	return tokens, links
}

func (s *memoryState) count() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.evictions
}

func (e *Engine) link(s state) string {
	s.Depth++
	s.V = e.catalog[s.N].revision

	b, err := json.Marshal(s)
	if err != nil {
		return ""
	}

	sealed := e.keys[0].Seal(nil, nil, b, []byte(e.Prefix())) //nolint:gosec // GCM generates the nonce.

	return e.Prefix() + enc().EncodeToString(sealed)
}

func (e *Engine) decode(ref string) (state, bool) {
	var s state
	if invalidLink(ref) {
		return s, false
	}

	raw, err := enc().DecodeString(ref)
	if err != nil || len(raw) <= 16 {
		return s, false
	}

	for _, key := range e.keys {
		data, err := key.Open(nil, nil, raw, []byte(e.Prefix()))
		if err != nil {
			continue
		}

		if !e.validReference(data, &s) {
			break
		}

		_, ok := e.catalog[s.N].Spec.Resources[s.R]

		return s, ok
	}

	return state{}, false
}

func invalidLink(ref string) bool { return len(ref) > 1024 || strings.ContainsAny(ref, "\r\n") }

func (e *Engine) validReference(data []byte, s *state) bool {
	return json.Unmarshal(data, s) == nil && e.enabled[s.N] && s.V == e.catalog[s.N].revision
}
