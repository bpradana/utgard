package utgard

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

func uuid(x uint64) string {
	y := x + 0x9e3779b97f4a7c15
	y = (y ^ y>>30) * 0xbf58476d1ce4e5b9
	y = (y ^ y>>27) * 0x94d049bb133111eb
	y ^= y >> 31

	return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x", x>>32, x>>16&0xffff, x&0xfff, 0x8000|y>>48&0x3fff, y&0xffffffffffff)
}

type settings struct {
	worldConfig
	investigation
	parallel        int
	prefix          string
	namespace       string
	domain          string
	bindings        map[string]string
	overrides       map[string]string
	headers         map[string]string
	enabled         map[string]bool
	tokens          map[string]bool
	keys            []cipher.AEAD
	customize       func(Request, *Response)
	resolve         func(context.Context, Metadata) string
	hit             func(context.Context, Event) Decision
	allowed         func(string) bool
	decisions       DecisionStore
	origins         ReferenceStore
	links           ReferenceStore
	limitsState     [3]int
	proxies         []string
	trusted         []netip.Prefix
	ipv4            int
	ipv6            int
	queries         []string
	reuse           time.Duration
	stateless       bool
	customJSON      bool
	customText      bool
	responseProfile string
	warnings        func(string)
	credentials     []string
	maxHeld         int
	rps             int
	burst           int
	held            chan struct{}
	mu              sync.Mutex
	clients         map[string]*bucket
	sweep           time.Time
	wait            func(context.Context, time.Duration) error
}

func defaults() settings {
	return settings{
		parallel: 4, ipv4: 32, ipv6: 64, reuse: 15 * time.Minute,
		warnings:    func(msg string) { slog.Warn(msg) },
		queries:     []string{"api_key"},
		namespace:   "v0/resources",
		headers:     map[string]string{"Vary": "Accept", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"},
		credentials: []string{"Authorization", "X-API-Key", "Api-Key"},
		maxHeld:     8,
		rps:         5,
		burst:       10,
		wait:        waitContext,
	}
}

// WithContinuationPath selects the relative continuation namespace without outer slashes.
func WithContinuationPath(path string) Option { return func(e *Engine) { e.namespace = path } }

// WithRouteScenarios binds relative discovery paths to catalog entries.
func WithRouteScenarios(routes map[string]string) Option {
	return func(e *Engine) { e.overrides = maps.Clone(routes) }
}

// WithHeaders replaces default response headers.
func WithHeaders(headers map[string]string) Option {
	return func(e *Engine) { e.headers = maps.Clone(headers) }
}

// WithResponseHook customizes errors, preflight responses and headers before size checks.
func WithResponseHook(f func(Request, *Response)) Option { return func(e *Engine) { e.customize = f } }

// WithEmailDomain selects a domain owned by the operator for synthetic addresses.
func WithEmailDomain(domain string) Option {
	return func(e *Engine) {
		if domain == "" {
			domain = "example.invalid"
		}

		e.domain = domain
		e.generators["faker.email"] = func(seed uint64) string { return fmt.Sprintf("member-%012x@%s", seed>>16, domain) }
	}
}

// WithClientLimit sets per-identity requests per second and burst.
func WithClientLimit(rps, burst int) Option { return func(e *Engine) { e.rps = rps; e.burst = burst } }

func (e *Engine) configure(explicit bool) error {
	if err := e.initWorld(); err != nil {
		return err
	}

	if err := e.initHistory(); err != nil {
		return err
	}

	e.prefix = e.base + "/" + e.namespace + "/"
	if e.parallel < 1 || e.parallel > 65536 || e.rps < 1 || e.burst < 1 || e.maxHeld < 1 || e.maxHeld > 65536 || len(e.namespace) > 128 || !regexp.MustCompile("^[a-z0-9_-]+(/[a-z0-9_-]+)*$").MatchString(e.namespace) {
		return fmt.Errorf("invalid limits or continuation path")
	}

	if e.domain != "" && (len(e.domain) > 253 || !regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`).MatchString(e.domain)) {
		return fmt.Errorf("invalid email domain")
	}

	for _, secret := range []string{e.secret, e.previous} {
		if secret == "" {
			continue
		}

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte("utgard/links/v1"))

		block, err := aes.NewCipher(mac.Sum(nil))
		if err != nil {
			return err
		}

		key, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return err
		}

		e.keys = append(e.keys, key)
	}

	e.bindings = map[string]string{}

	e.enabled = map[string]bool{}
	for _, n := range e.names {
		e.enabled[n] = true
	}

	standard := map[string]string{"config": "configuration", "backups": "backups", "exports": "exports", "debug": "observability"}

	for _, path := range e.routes {
		rel := strings.TrimPrefix(path, e.base+"/")

		name := e.names[0]
		if n := standard[rel]; n != "" && (!explicit || slices.Contains(e.names, n)) {
			name = n
		}

		e.bindings[path] = name
	}

	for rel, n := range e.overrides {
		path := e.base + "/" + rel
		if e.bindings[path] == "" || e.catalog[n].revision == "" {
			return fmt.Errorf("invalid binding %q", rel)
		}

		e.bindings[path] = n
	}

	for _, name := range e.bindings {
		e.enabled[name] = true
	}

	for n := range e.tokens {
		if !e.enabled[n] || len(e.credentials)+len(e.queries) == 0 {
			return fmt.Errorf("invalid honeytoken configuration for %q", n)
		}
	}

	e.clients = map[string]*bucket{}

	e.held = make(chan struct{}, e.maxHeld)
	for _, limit := range e.limitsState {
		if limit < 0 {
			return fmt.Errorf("invalid store limit")
		}
	}

	if e.decisions == nil {
		e.decisions = newMemory(e.limitsState[0])
	}

	if e.origins == nil {
		e.origins = newMemory(e.limitsState[1])
	}

	if e.links == nil {
		e.links = newMemory(e.limitsState[2])
	}

	if err := e.configureIdentity(); err != nil {
		return err
	}

	return e.configureProfile()
}

func (e *Engine) response(status int) Response {
	h := maps.Clone(e.headers)
	if h == nil {
		h = map[string]string{}
	}

	return Response{Status: status, ContentType: "application/json", Headers: h}
}

func (e *Engine) finish(r Request, out *Response) {
	defer func() {
		if recover() != nil {
			*out = e.response(500)
		}
	}()

	if out.Status >= 400 {
		out.Body, _ = json.Marshal(map[string]string{"error": http.StatusText(out.Status)})
	}

	if e.customize != nil {
		e.customize(r, out)
	}

	if out.Status < 200 || out.Status > 599 {
		*out = e.response(500)
	}

	if len(out.Body) > e.budget.MaxResponseBytes {
		*out = e.response(503)
	}

	if r.Method == "HEAD" || out.Status == 204 || out.Status == 205 || out.Status == 304 {
		out.Body = nil
	}
}
