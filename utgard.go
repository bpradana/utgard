package utgard

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

type (
	// Request carries only the method, path without query, and Accept header.
	Request struct {
		Method string
		Path   string
		Accept string
	}

	// Response describes the status, headers and bounded body for an adapter to write.
	Response struct {
		Status      int
		ContentType string
		Headers     map[string]string
		Body        []byte
	}
)

// Event reports the outcome of a matched request without raw request data.
type Event struct {
	JourneyExpires time.Time
	ClientRef      string
	Behavior       Behavior

	Step        string
	Parent      string
	EntityRef   string
	Edge        string
	Offered     []string
	CrossClient bool
	Score       float64

	From         string
	OriginRef    string
	Selection    string
	Route        string
	Preference   string
	Related      string
	Signals      []Signal
	ClientID     string
	Kind         string
	Journey      string
	Scenario     string
	Resource     string
	Timestamp    time.Time
	Method       string
	UserAgent    string
	BudgetReason string
	Depth        uint64
	Status       int
	Bytes        int
	Duration     time.Duration
	Inflight     int
}

type (
	// Observer receives synchronous events. Implementations must be fast and concurrency safe.
	Observer interface{ Observe(context.Context, Event) }

	// ObserverFunc adapts a callback to Observer.
	ObserverFunc func(context.Context, Event)
)

// Observe invokes the wrapped callback.
func (f ObserverFunc) Observe(c context.Context, v Event) { f(c, v) }

// Multi dispatches each event to observers sequentially in registration order.
func Multi(obs ...Observer) Observer {
	return ObserverFunc(func(c context.Context, v Event) {
		for _, o := range obs {
			func() { defer func() { _ = recover() }(); o.Observe(c, v) }()
		}
	})
}

type (
	// Budget caps per-engine admission, concurrent generation and serialized response bytes.
	Budget struct {
		RequestsPerSecond int
		Burst             int
		MaxConcurrency    int
		MaxResponseBytes  int
	}

	// Engine serves synthetic resources and is safe for concurrent requests after construction.
	Engine struct {
		settings
		previewSeed string
		secret      string
		previous    string
		base        string
		preset      string
		names       []string
		routes      []string
		files       fs.FS
		catalog     map[string]pack
		generators  map[string]Generator
		renderers   map[string]Renderer
		ttl         time.Duration
		budget      Budget
		limiter     *rate.Limiter
		slots       chan struct{}
		observer    Observer
	}
)

// Option configures an engine during construction.
type Option func(*Engine)

// WithPreviewSeed makes local simulations reproducible. Never use it on a server.
func WithPreviewSeed(seed string) Option { return func(e *Engine) { e.previewSeed = seed } }

// WithSecret sets the required encryption key. Use at least 32 random bytes shared by all replicas.
func WithSecret(v string) Option { return func(e *Engine) { e.secret = v } }

// WithPreviousSecret accepts links encrypted with a prior key during rotation.
func WithPreviousSecret(v string) Option { return func(e *Engine) { e.previous = v } }

// WithBasePath sets the absolute route prefix, which defaults to /api.
func WithBasePath(v string) Option { return func(e *Engine) { e.base = v } }

// WithPreset selects a named scenario set. The default is minimal.
func WithPreset(v string) Option { return func(e *Engine) { e.preset = v } }

// WithScenarios selects an ordered list of packs, overriding the preset when nonempty.
func WithScenarios(v ...string) Option { return func(e *Engine) { e.names = slices.Clone(v) } }

// WithDefaultRoutes explicitly reserves the demonstration endpoints.
func WithDefaultRoutes() Option {
	return WithRoutes("admin", "debug", "config", "v0", "v0/openapi.json", "backups", "exports")
}

// WithRoutes replaces discovery paths with names relative to the base path.
func WithRoutes(v ...string) Option { return func(e *Engine) { e.routes = slices.Clone(v) } }

// WithScenarioFS adds trusted JSON and YAML files to the built-in catalog at startup.
func WithScenarioFS(v fs.FS) Option { return func(e *Engine) { e.files = v } }

// WithGenerator registers a deterministic field generator by name.
func WithGenerator(n string, g Generator) Option {
	return func(e *Engine) {
		if n == "timestamp" {
			e.customTime = true
		}

		e.generators[n] = g
	}
}

// WithRenderer registers an encoder under an exact media type.
func WithRenderer(n string, r Renderer) Option {
	return func(e *Engine) {
		e.renderers[n] = r
		switch n {
		case "application/json":
			e.customJSON = true
		case "text/plain":
			e.customText = true
		}
	}
}

// WithObserver sets the event sink. Use Multi to combine sinks.
func WithObserver(v Observer) Option { return func(e *Engine) { e.observer = v } }

// WithJourneyTTL sets the lifetime from initial discovery. The default is 24 hours.
func WithJourneyTTL(v time.Duration) Option { return func(e *Engine) { e.ttl = v } }

// WithBudget replaces all resource limits. Start with DefaultBudget to change a single limit.
func WithBudget(b Budget) Option { return func(e *Engine) { e.budget = b } }

// DefaultBudget allows 50 requests per second, burst 100, 32 concurrent generators and 8192 bytes.
func DefaultBudget() Budget { return Budget{50, 100, 32, 8192} }

// New validates the options and compiles the catalog before returning an engine.
func New(opts ...Option) (*Engine, error) {
	e := &Engine{
		settings: defaults(),
		base:     "/api",
		preset:   "minimal",
		ttl:      24 * time.Hour,
		budget:   DefaultBudget(),

		catalog:   map[string]pack{},
		renderers: defaultRenderers(),
		generators: map[string]Generator{
			"uuid":      uuid,
			"reference": func(x uint64) string { return fmt.Sprintf("%012x", x>>16) },
			"company":   func(x uint64) string { return fmt.Sprintf("Harbor %04d", x%10000) },
			"city":      func(x uint64) string { return []string{"Oak Bay", "Silver Falls", "Lake Cedar"}[x%3] },
			"timestamp": timestamp,
		},
	}
	registerFaker(e.generators)

	for _, o := range opts {
		o(e)
	}

	for name, render := range e.renderers {
		if render == nil || name == "" {
			return nil, fmt.Errorf("invalid renderer %q", name)
		}
	}

	for name, generate := range e.generators {
		if generate == nil || name == "" {
			return nil, fmt.Errorf("invalid generator %q", name)
		}
	}

	b := e.budget
	if len(e.secret) < 32 || e.previous != "" && len(e.previous) < 32 {
		return nil, fmt.Errorf("encryption keys must be at least 32 bytes")
	}

	if b.RequestsPerSecond < 1 || b.Burst < 1 || b.MaxConcurrency < 1 || b.MaxConcurrency > 65536 || b.MaxResponseBytes < 1024 || b.MaxResponseBytes > 1048576 || e.ttl < time.Second {
		return nil, fmt.Errorf("invalid budget or journey lifetime")
	}

	if e.base != "" && !regexp.MustCompile("^(/[a-z0-9_-]+)+$").MatchString(e.base) || len(e.base) > 128 || len(e.routes) == 0 {
		return nil, fmt.Errorf("invalid base path or empty routes")
	}

	segment := regexp.MustCompile("^[a-zA-Z0-9_.-]+$")

	for i, v := range e.routes {
		if len(v) > 256 || strings.TrimSuffix(v, "/") == e.namespace || strings.HasPrefix(v, e.namespace+"/") || slices.Contains(e.routes[:i], e.base+"/"+v) {
			return nil, fmt.Errorf("invalid route %q", v)
		}

		for _, part := range strings.Split(strings.TrimSuffix(v, "/"), "/") {
			if part == "." || part == ".." || !segment.MatchString(part) {
				return nil, fmt.Errorf("invalid route %q", v)
			}
		}

		e.routes[i] = e.base + "/" + v
	}

	if err := e.load(builtin); err != nil {
		return nil, err
	}

	if e.files != nil {
		if err := e.load(e.files); err != nil {
			return nil, err
		}
	}

	explicit := len(e.names) > 0
	if !explicit {
		switch e.preset {
		case "minimal":
			e.names = []string{"organizations"}
		case "all":
			e.names = slices.Sorted(maps.Keys(e.catalog))
		case "enterprise":
			e.names = []string{"organizations", "hr", "crm", "documents", "messaging"}
		case "commerce":
			e.names = []string{"marketplace", "inventory", "fulfillment", "billing"}
		case "platform":
			e.names = []string{"infrastructure", "projects", "pipelines", "registry", "deployments", "observability"}
		default:
			return nil, fmt.Errorf("unknown preset %q", e.preset)
		}
	}

	for i, n := range e.names {
		if _, ok := e.catalog[n]; !ok || slices.Contains(e.names[:i], n) {
			return nil, fmt.Errorf("unknown or duplicate scenario %q", n)
		}
	}

	e.slots = make(chan struct{}, b.MaxConcurrency)
	e.limiter = rate.NewLimiter(rate.Limit(b.RequestsPerSecond), b.Burst)

	if err := e.configure(explicit); err != nil {
		return nil, err
	}

	return e, nil
}

// Generators lists the field names available to scenario authors, including custom generators.
func (e *Engine) Generators() []string {
	names := slices.AppendSeq([]string{"enum"}, maps.Keys(e.generators))
	names = append(names, worldGenerators...)
	slices.Sort(names)

	return slices.Compact(names)
}

// Prefix returns the reserved continuation namespace including its trailing slash.
func (e *Engine) Prefix() string { return e.prefix }

// Routes returns discovery paths and the continuation template for collision checks.
func (e *Engine) Routes() []string { return append(slices.Clone(e.routes), e.Prefix()+"{ref}") }

type state struct {
	Entry  string
	Parent string  `json:"p,omitempty"`
	Edge   string  `json:"l,omitempty"`
	Reason string  `json:"c,omitempty"`
	Score  float64 `json:"w,omitempty"`
	From   string  `json:",omitempty"`
	ID     string
	N      string
	R      string
	V      string
	Seed   string
	Day    int64 `json:",omitempty"`
	At     int64
	Prefer string `json:",omitempty"`
	Exp    int64
	Depth  uint64
	Page   uint64
}

func sign(k, s string) []byte {
	m := hmac.New(sha256.New, []byte(k))
	m.Write([]byte(s))

	return m.Sum(nil)[:16]
}

var enc = base64.RawURLEncoding.Strict()

func (e *Engine) link(s state) string {
	s.Depth++
	s.V = e.catalog[s.N].revision
	b, _ := json.Marshal(s)

	return e.Prefix() + enc.EncodeToString(e.keys[0].Seal(nil, nil, b, []byte(e.Prefix()))) //nolint:gosec // NewGCMWithRandomNonce generates the nonce internally.
}

func (e *Engine) decode(ref string) (state, bool) {
	var s state
	if len(ref) > 1024 || strings.ContainsAny(ref, "\r\n") {
		return s, false
	}

	raw, err := enc.DecodeString(ref)
	if err != nil || len(raw) <= 16 {
		return s, false
	}

	for _, key := range e.keys {
		data, err := key.Open(nil, nil, raw, []byte(e.Prefix()))
		if err != nil {
			continue
		}

		if json.Unmarshal(data, &s) != nil || !e.enabled[s.N] || s.V != e.catalog[s.N].revision {
			break
		}

		if _, ok := e.catalog[s.N].Spec.Resources[s.R]; !ok {
			break
		}

		return s, true
	}

	return state{}, false
}

// Handle returns a response and true for decoy requests. On false, pass the request through unchanged.
func (e *Engine) Handle(ctx context.Context, r Request) (Response, bool) {
	return e.HandleWithMetadata(ctx, r, Metadata{})
}

// Metadata carries optional transport data without retaining request buffers.
type Metadata struct {
	RawQuery  string
	UserAgent string
	ClientID  string
	PeerIP    string
	Header    func(string) string
}

// HandleWithMetadata handles a request with a bounded, untrusted client label.
func (e *Engine) HandleWithMetadata(ctx context.Context, r Request, m Metadata) (out Response, handled bool) {
	cont := strings.HasPrefix(r.Path, e.Prefix())

	name, entry := e.bindings[r.Path]
	if !cont && !entry && e.hit == nil && len(e.tokens) == 0 {
		return
	}

	id := e.identity(ctx, m)
	if res, ok := e.guard(ctx, r, m, id); ok {
		return res, true
	}

	if !cont && !entry {
		return
	}

	return e.serveDecoy(ctx, r, m, id, name, cont)
}

func (e *Engine) serveDecoy(ctx context.Context, r Request, m Metadata, id, name string, cont bool) (out Response, handled bool) {
	handled = true
	start := time.Now()
	agent := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return ' '
		}

		return r
	}, m.UserAgent[:min(128, len(m.UserAgent))])
	ev := Event{ClientID: id, Kind: "rate_limited", Timestamp: e.now().UTC(), Method: observedMethod(r.Method), UserAgent: strings.Clone(strings.TrimSpace(agent))}
	out = e.response(429)
	finished := false

	defer func() {
		if recover() != nil {
			out.Status = 500
			out.Body = nil
			ev.Kind = "render_failed"
		}

		if !finished {
			e.finish(r, &out)
		}

		if out.Status >= 500 && ev.Kind != "link_store_failed" {
			ev.Kind = "render_failed"
		}

		ev.Status = out.Status
		ev.Bytes = len(out.Body)
		ev.Duration = time.Since(start)

		ev.Inflight = len(e.slots)
		e.track(ctx, &ev)

		if ev.Kind == "discovery" && out.Status == 200 || ev.Kind == "method_not_allowed" && ev.Route != "" && r.Method != "OPTIONS" {
			e.react(ctx, ev)
		}

		if e.observer != nil {
			e.observe(ctx, ev)
		}
	}()

	client, reason := e.reserve(id, start)
	if reason != "" {
		ev.BudgetReason = reason
		out.Headers["Retry-After"] = "1"

		return
	}
	defer e.release(client)

	if !e.limiter.Allow() {
		ev.BudgetReason = "rate"
		out.Headers["Retry-After"] = "1"

		return
	}

	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	default:
		ev.BudgetReason = "concurrency"
		out.Headers["Retry-After"] = "1"

		return
	}

	if r.Method != "GET" && r.Method != "HEAD" {
		out.Status = 405
		out.Headers["Allow"] = "GET, HEAD"

		ev.Kind = "method_not_allowed"
		if !cont {
			ev.Route = strings.Clone(strings.TrimPrefix(r.Path, e.base+"/"))
			ev.Scenario = name
			ev.Resource = e.catalog[name].Spec.Entry
		}

		return
	}

	linkCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()

	var s state

	if cont {
		var ok bool

		var err error

		s, ok, err = e.resolveLink(linkCtx, strings.TrimPrefix(r.Path, e.Prefix()))
		if err != nil {
			out.Status = 503
			ev.Kind = "link_store_failed"

			return
		}

		if !ok {
			out.Status = 404
			ev.Kind = "invalid_reference"

			return
		}

		if time.Now().Unix() >= s.Exp {
			out.Status = 404
			ev.Kind = "expired"

			return
		}

		ev.Kind = "exploration"
		if s.Depth >= 3 {
			ev.Kind = "sustained_exploration"
		}

		if s.Depth >= 10 {
			ev.Kind = "deep_exploration"
		}
	} else {
		ev.Route = strings.Clone(strings.TrimPrefix(r.Path, e.base+"/"))

		s.Prefer, s.Reason, s.Score = e.preference(ctx, id, name)

		s.At = e.reference.Unix()
		if e.live {
			s.At = e.now().Unix()
		}

		var randomID [12]byte
		if e.previewSeed == "" {
			rand.Read(randomID[:])
		} else {
			copy(randomID[:], sign(e.secret, e.previewSeed))
		}

		s.ID = enc.EncodeToString(randomID[:])
		s.N = name
		s.Seed = enc.EncodeToString(sign(e.secret, "record/"+r.Path+"/"+e.previewSeed))
		s.R = e.catalog[s.N].Spec.Entry

		s.Exp = time.Now().Add(e.ttl).Unix()
		if e.previewSeed != "" {
			s.Exp = 4102444800
		}

		s.Entry = ev.Route

		s.V = e.catalog[name].revision
		if !e.stateless && id != "" && e.reuse > 0 {
			key := e.stateKey("entry", e.ClientRef(id)+e.prefix+"/"+s.Entry+"/"+name+"/"+s.V)

			var ok bool

			s, ok = e.retain(linkCtx, key, s, min(e.reuse, time.Until(time.Unix(s.Exp, 0))))
			if !ok {
				out.Status = 503
				ev.Kind = "link_store_failed"

				return
			}
		}

		ev.Kind = "discovery"
	}

	ev.JourneyExpires = time.Unix(s.Exp, 0).UTC()
	ev.Journey = s.ID
	ev.From = s.From
	ev.Parent = s.Parent
	ev.Edge = s.Edge
	ev.Depth = s.Depth
	ev.Scenario = s.N
	ev.Resource = s.R

	link := e.link
	if !e.stateless {
		link = func(dst state) string { return e.shortLink(linkCtx, dst) }
	}

	rec := e.record(s, &ev, link)
	if mem, ok := e.links.(*memoryState); ok && !e.stateless && len(rec.Links)+1 > mem.capacity {
		out.Status = 503
		ev.Kind = "link_store_failed"

		return
	}

	for _, url := range rec.Links {
		if url == "" {
			out.Status = 503
			ev.Kind = "link_store_failed"

			return
		}
	}

	mime := e.mediaType(r.Accept)
	if path.Base(r.Path) == "openapi.json" {
		mime = "application/vnd.oai.openapi+json"
	}

	var token string
	if e.tokens[s.N] && s.R == e.catalog[s.N].Spec.Entry && r.Method == "GET" && id != "" && mime != "application/vnd.oai.openapi+json" {
		token = e.credential(s, id)
		rec.Fields["api_key"] = token
	}

	body, err := e.renderers[mime](rec)
	if err != nil || len(body) > e.budget.MaxResponseBytes {
		out.Status = 503
		ev.Kind = "render_failed"

		return
	}

	out.Status = 200
	out.Body = body
	out.ContentType = mime

	if token == "" {
		return
	}

	// A response hook can suppress the credential or turn success into an error.
	e.finish(r, &out)

	finished = true

	if !bytes.Contains(out.Body, []byte(token)) {
		return
	}

	if out.Status != 200 {
		// A status-only override must not expose an unregistered credential.
		out.Body = nil
		return
	}

	if e.issue(ctx, s, id) != "" {
		return
	}

	if e.customize != nil {
		// Do not repeat a host hook or leak a credential we could not register.
		out = e.response(503)
		return
	}

	delete(rec.Fields, "api_key")

	body, err = e.renderers[mime](rec)
	if err != nil || len(body) > e.budget.MaxResponseBytes || bytes.Contains(body, []byte(token)) {
		out = e.response(503)
		return
	}

	out.Body = body

	return
}

func (e *Engine) observe(c context.Context, v Event) {
	if e.observer == nil {
		return
	}

	defer func() { _ = recover() }()

	e.observer.Observe(c, v)
}

func (e *Engine) record(s state, ev *Event, link func(state) string) Record {
	rec := Record{Scenario: s.N, Resource: s.R, Page: s.Page, Links: map[string]string{}}

	resource := e.catalog[s.N].Spec.Resources[s.R]

	rec.Fields = e.values(s)

	ev.EntityRef = enc.EncodeToString(sign(e.worldSeed, fmt.Sprintf("%s/%v", resource.Entity, rec.Fields["id"])))
	if rec.Fields["id"] == nil {
		ev.EntityRef = enc.EncodeToString(sign(e.worldSeed, fmt.Sprintf("%s/%s/%d/%d", s.N, s.R, s.Day, s.Page)))
	}

	ev.Step = enc.EncodeToString(sign(s.ID, fmt.Sprintf("%s/%s/%s/%d/%d/%s", s.Parent, s.N, s.R, s.Day, s.Page, s.Edge)))
	s.Parent = ev.Step

	s.Edge = "relation"
	if resource.Entity == "organization" || resource.Entity == "department" {
		s.Day = 0
	}

	s.From = s.N
	next := s
	next.Edge = "next"
	next.Page++

	if s.N == "organizations" {
		switch s.R {
		case "companies":
			next.R = "departments"
			next.Page = 0
		case "departments":
			if next.Page >= uint64(len(e.org.Departments)) {
				next.R = "teams"
				next.Page = 0
			}
		}
	}

	if e.hasNext(s) {
		rec.Links["next"] = link(next)
	}

	if recent, ok := e.older(s); ok {
		rec.Links[recent.Edge] = link(recent)
	}

	for k, v := range resource.Relations {
		if resource.Entity == "department" && k == "teams" && rec.Fields["status"] == "vacant" {
			continue
		}

		child := s

		child.Edge = k
		child.R = v.Resource
		child.Page = e.entityIndex(resource.Entity, e.catalog[s.N].Spec.Resources[v.Resource].Entity, s.Page)

		if v.Cardinality == "one" && resource.Entity == "" {
			child.Page = 0
		}

		rec.Links[k] = link(child)
	}

	if target, ok := e.related(s); ok {
		target.Edge = "related"
		rec.Links["related"] = link(target)
		ev.Offered = append(ev.Offered, target.N)
		ev.Preference = s.Prefer
		ev.Related = target.N

		ev.Selection = "declared"
		if target.N == s.Prefer {
			ev.Selection = s.Reason
			ev.Score = s.Score
		}

		for _, dst := range resource.Related {
			n, k, _ := strings.Cut(dst, ".")
			if !e.enabled[n] || n == target.N && k == target.R {
				continue
			}

			ev.Offered = append(ev.Offered, n)
			other := s
			other.N, other.R = n, k
			other.Page = e.recordIndex(s, resource.Entity, e.catalog[n].Spec.Resources[k].Entity)
			other.Edge = n + "." + k
			rec.Links[other.Edge] = link(other)
		}
	}

	return rec
}
