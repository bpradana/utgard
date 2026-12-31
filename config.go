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

	"golang.org/x/time/rate"
)

func uuid(seed uint64) string {
	const increment, firstMix, secondMix, finalShift = 0x9e3779b97f4a7c15, 0xbf58476d1ce4e5b9, 0x94d049bb133111eb, 31

	mixed := seed + increment
	mixed = (mixed ^ mixed>>30) * firstMix
	mixed = (mixed ^ mixed>>27) * secondMix
	mixed ^= mixed >> finalShift

	return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x", seed>>32, seed>>16&0xffff, seed&0xfff,
		0x8000|mixed>>48&0x3fff, mixed&0xffffffffffff)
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
		credentials: []string{authorizationHeader, "X-API-Key", "Api-Key"},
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
	err := e.initWorld()
	if err != nil {
		return err
	}

	err = e.initHistory()
	if err != nil {
		return err
	}

	err = e.validateLimits()
	if err != nil {
		return err
	}

	err = e.configureKeys()
	if err != nil {
		return err
	}

	e.bindRoutes(explicit)

	err = e.configureOverrides()
	if err != nil {
		return err
	}

	err = e.configureStores()
	if err != nil {
		return err
	}

	err = e.configureIdentity()
	if err != nil {
		return err
	}

	return e.configureProfile()
}

func (e *Engine) response(status int) Response {
	h := maps.Clone(e.headers)
	if h == nil {
		h = map[string]string{}
	}

	return Response{Status: status, ContentType: fallback, Headers: h}
}

func (e *Engine) finish(r Request, out *Response) {
	defer func() {
		if recover() != nil {
			*out = e.response(500)
		}
	}()

	if out.Status >= http.StatusBadRequest {
		body, err := json.Marshal(map[string]string{"error": http.StatusText(out.Status)})
		if err != nil {
			*out = e.response(500)

			return
		}

		out.Body = body
	}

	if e.customize != nil {
		e.customize(r, out)
	}

	e.validateResponse(r, out)
}

func (e *Engine) validateLimits() error {
	e.prefix = e.base + "/" + e.namespace + "/"
	if !e.validClientLimits() || len(e.namespace) > 128 ||
		!regexp.MustCompile("^[a-z0-9_-]+(/[a-z0-9_-]+)*$").MatchString(e.namespace) {
		return configError("invalid limits or continuation path")
	}

	if e.domain != "" && (len(e.domain) > 253 ||
		!regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`).MatchString(e.domain)) {
		return configError("invalid email domain")
	}

	return nil
}

func (e *Engine) configureKeys() error {
	for _, secret := range []string{e.secret, e.previous} {
		if secret == "" {
			continue
		}

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte("utgard/links/v1"))

		block, err := aes.NewCipher(mac.Sum(nil))
		if err != nil {
			return fmt.Errorf("configure link key: %w", err)
		}

		key, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return fmt.Errorf("configure link key: %w", err)
		}

		e.keys = append(e.keys, key)
	}

	return nil
}

func (e *Engine) configureOverrides() error {
	for rel, scenarioName := range e.overrides {
		path := e.base + "/" + rel
		if e.bindings[path] == "" || e.catalog[scenarioName].revision == "" {
			return fmt.Errorf("%w %q", configError("invalid binding"), rel)
		}

		e.bindings[path] = scenarioName
	}

	for _, name := range e.bindings {
		e.enabled[name] = true
	}

	return e.validateTokens()
}

func (e *Engine) validateTokens() error {
	for n := range e.tokens {
		if !e.enabled[n] || len(e.credentials)+len(e.queries) == 0 {
			return fmt.Errorf("%w %q", configError("invalid honeytoken configuration for"), n)
		}
	}

	return nil
}

func (e *Engine) configureStores() error {
	e.clients = map[string]*bucket{}

	e.held = make(chan struct{}, e.maxHeld)
	for _, limit := range e.limitsState {
		if limit < 0 {
			return configError("invalid store limit")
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

	return nil
}

func (e *Engine) validClientLimits() bool {
	return e.parallel >= 1 && e.parallel <= 65536 && e.rps >= 1 && e.burst >= 1 && e.maxHeld >= 1 && e.maxHeld <= 65536
}

func (e *Engine) bindRoutes(explicit bool) {
	e.bindings = map[string]string{}

	e.enabled = map[string]bool{}
	for _, n := range e.names {
		e.enabled[n] = true
	}

	standard := map[string]string{
		"config": "configuration", "backups": "backups",
		"exports": "exports", "debug": "observability",
	}

	for _, path := range e.routes {
		rel := strings.TrimPrefix(path, e.base+"/")

		name := e.names[0]
		if n := standard[rel]; n != "" && (!explicit || slices.Contains(e.names, n)) {
			name = n
		}

		e.bindings[path] = name
	}
}

func (e *Engine) validateResponse(r Request, out *Response) {
	if out.Status < 200 || out.Status > 599 {
		*out = e.response(500)
	}

	if len(out.Body) > e.budget.MaxResponseBytes {
		*out = e.response(503)
	}

	if r.Method == http.MethodHead || out.Status == 204 || out.Status == 205 || out.Status == 304 {
		out.Body = nil
	}
}

func (e *Engine) setup() error {
	explicit := len(e.names) > 0
	if !explicit {
		err := e.choosePreset()
		if err != nil {
			return err
		}
	}

	for i, n := range e.names {
		if _, ok := e.catalog[n]; !ok || slices.Contains(e.names[:i], n) {
			return fmt.Errorf("%w %q", configError("unknown or duplicate scenario"), n)
		}
	}

	b := e.budget
	e.slots = make(chan struct{}, b.MaxConcurrency)
	e.limiter = rate.NewLimiter(rate.Limit(b.RequestsPerSecond), b.Burst)

	err := e.configure(explicit)
	if err != nil {
		return err
	}

	return nil
}

func (e *Engine) choosePreset() error {
	switch e.preset {
	case "minimal":
		e.names = []string{"organizations"}
	case "all":
		e.names = slices.Sorted(maps.Keys(e.catalog))
	case enterpriseProfile:
		e.names = []string{"organizations", "hr", "crm", "documents", messagingScenario}
	case commerceProfile:
		e.names = []string{"marketplace", "inventory", "fulfillment", "billing"}
	case platformProfile:
		e.names = []string{"infrastructure", "projects", "pipelines", "registry", "deployments", "observability"}
	default:
		return fmt.Errorf("%w %q", configError("unknown preset"), e.preset)
	}

	return nil
}

func (e *Engine) loadScenarios() error {
	err := e.load(builtin)
	if err != nil {
		return err
	}

	if e.files != nil {
		err := e.load(e.files)
		if err != nil {
			return err
		}
	}

	return nil
}

func (e *Engine) prepareRoutes() error {
	if e.base != "" && !regexp.MustCompile("^(/[a-z0-9_-]+)+$").MatchString(e.base) ||
		len(e.base) > 128 || len(e.routes) == 0 {
		return configError("invalid base path or empty routes")
	}

	segment := regexp.MustCompile("^[a-zA-Z0-9_.-]+$")

	for i, v := range e.routes {
		if !e.validRoute(segment, v) || slices.Contains(e.routes[:i], e.base+"/"+v) {
			return fmt.Errorf("%w %q", configError("invalid route"), v)
		}

		e.routes[i] = e.base + "/" + v
	}

	return nil
}

func (e *Engine) validateRegistry() error {
	for name, render := range e.renderers {
		if render == nil || name == "" {
			return fmt.Errorf("%w %q", configError("invalid renderer"), name)
		}
	}

	for name, generate := range e.generators {
		if generate == nil || name == "" {
			return fmt.Errorf("%w %q", configError("invalid generator"), name)
		}
	}

	return nil
}

func validSegments(segment *regexp.Regexp, v string) bool {
	for part := range strings.SplitSeq(strings.TrimSuffix(v, "/"), "/") {
		if part == "." || part == ".." || !segment.MatchString(part) {
			return false
		}
	}

	return true
}

func (e *Engine) validateBudget() error {
	b := e.budget
	if len(e.secret) < 32 || e.previous != "" && len(e.previous) < 32 {
		return configError("encryption keys must be at least 32 bytes")
	}

	if !validBudget(b) || e.ttl < time.Second {
		return configError("invalid budget or journey lifetime")
	}

	return nil
}

func validBudget(b Budget) bool {
	return b.RequestsPerSecond >= 1 && b.Burst >= 1 && b.MaxConcurrency >= 1 &&
		b.MaxConcurrency <= 65536 && b.MaxResponseBytes >= 1024 && b.MaxResponseBytes <= 1048576
}

func (e *Engine) validRoute(segment *regexp.Regexp, route string) bool {
	return len(route) <= 256 && strings.TrimSuffix(route, "/") != e.namespace &&
		!strings.HasPrefix(route, e.namespace+"/") && validSegments(segment, route)
}

type configError string

func (message configError) Error() string { return string(message) }
