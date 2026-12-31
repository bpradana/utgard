package utgard

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"path"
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
	Observer interface {
		Observe(ctx context.Context, event Event)
	}

	// ObserverFunc adapts a callback to Observer.
	ObserverFunc func(context.Context, Event)
)

// Observe invokes the wrapped callback.
func (f ObserverFunc) Observe(c context.Context, v Event) { f(c, v) }

// Multi dispatches each event to observers sequentially in registration order.
func Multi(obs ...Observer) Observer {
	return ObserverFunc(func(c context.Context, v Event) {
		for _, o := range obs {
			func() { defer recoverCallback(); o.Observe(c, v) }()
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
func WithGenerator(name string, generator Generator) Option {
	return func(e *Engine) {
		if name == timestampGenerator {
			e.customTime = true
		}

		e.generators[name] = generator
	}
}

// WithRenderer registers an encoder under an exact media type.
func WithRenderer(n string, r Renderer) Option {
	return func(e *Engine) {
		e.renderers[n] = r
		switch n {
		case fallback:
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

		catalog: map[string]pack{},

		generators: map[string]Generator{
			"uuid":             uuid,
			"reference":        func(x uint64) string { return fmt.Sprintf("%012x", x>>16) },
			"company":          func(x uint64) string { return fmt.Sprintf("Harbor %04d", x%10000) },
			"city":             func(x uint64) string { return []string{"Oak Bay", "Silver Falls", "Lake Cedar"}[x%3] },
			timestampGenerator: timestamp,
		},
	}
	e.renderers = e.defaultRenderers()
	registerFaker(e.generators)

	for _, o := range opts {
		o(e)
	}

	err := e.validateRegistry()
	if err != nil {
		return nil, err
	}

	err = e.validateBudget()
	if err != nil {
		return nil, err
	}

	err = e.prepareRoutes()
	if err != nil {
		return nil, err
	}

	err = e.loadScenarios()
	if err != nil {
		return nil, err
	}

	err = e.setup()
	if err != nil {
		return nil, err
	}

	return e, nil
}

// Generators lists the field names available to scenario authors, including custom generators.
func (e *Engine) Generators() []string {
	names := slices.AppendSeq([]string{enumGenerator}, maps.Keys(e.generators))
	names = append(names, worldGenerators()...)
	slices.Sort(names)

	return slices.Compact(names)
}

// Prefix returns the reserved continuation namespace including its trailing slash.
func (e *Engine) Prefix() string { return e.prefix }

// Routes returns discovery paths and the continuation template for collision checks.
func (e *Engine) Routes() []string { return append(slices.Clone(e.routes), e.Prefix()+"{ref}") }

type state struct {
	Entry  string  `json:"Entry"`
	Parent string  `json:"p,omitempty"`
	Edge   string  `json:"l,omitempty"`
	Reason string  `json:"c,omitempty"`
	Score  float64 `json:"w,omitempty"`
	From   string  `json:",omitempty"`
	ID     string  `json:"ID"`
	N      string  `json:"N"`
	R      string  `json:"R"`
	V      string  `json:"V"`
	Seed   string  `json:"Seed"`
	Day    int64   `json:",omitempty"`
	At     int64   `json:"At"`
	Prefer string  `json:",omitempty"`
	Exp    int64   `json:"Exp"`
	Depth  uint64  `json:"Depth"`
	Page   uint64  `json:"Page"`
}

func sign(k, s string) []byte {
	m := hmac.New(sha256.New, []byte(k))
	m.Write([]byte(s))

	return m.Sum(nil)[:16]
}

func enc() *base64.Encoding { return base64.RawURLEncoding.Strict() }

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
func (e *Engine) HandleWithMetadata(ctx context.Context, r Request, metadata Metadata) (Response, bool) {
	cont := strings.HasPrefix(r.Path, e.Prefix())

	name, entry := e.bindings[r.Path]
	if !cont && !entry && e.hit == nil && len(e.tokens) == 0 {
		return Response{}, false
	}

	id := e.identity(ctx, metadata)
	if res, ok := e.guard(ctx, r, metadata, id); ok {
		return res, true
	}

	if !cont && !entry {
		return Response{}, false
	}

	return e.serveDecoy(ctx, r, metadata, id, name, cont)
}

func (e *Engine) observe(ctx context.Context, event Event) {
	if e.observer == nil {
		return
	}

	defer recoverCallback()

	e.observer.Observe(ctx, event)
}

func (e *Engine) record(s state, ev *Event, link func(state) string) Record {
	rec := Record{Scenario: s.N, Resource: s.R, Page: s.Page, Links: map[string]string{}}

	resource := e.catalog[s.N].Spec.Resources[s.R]

	rec.Fields = e.values(s)

	ev.EntityRef = enc().EncodeToString(sign(e.worldSeed, fmt.Sprintf("%s/%v", resource.Entity, rec.Fields["id"])))
	if rec.Fields["id"] == nil {
		ev.EntityRef = enc().EncodeToString(sign(e.worldSeed, fmt.Sprintf("%s/%s/%d/%d", s.N, s.R, s.Day, s.Page)))
	}

	ev.Step = enc().EncodeToString(sign(s.ID, fmt.Sprintf("%s/%s/%s/%d/%d/%s", s.Parent, s.N, s.R, s.Day, s.Page, s.Edge)))
	s.Parent = ev.Step

	s.Edge = "relation"
	if resource.Entity == entityOrganization || resource.Entity == entityDepartment {
		s.Day = 0
	}

	s.From = s.N

	next := e.nextRecord(s)
	if e.hasNext(s) {
		rec.Links[nextEdge] = link(next)
	}

	if recent, ok := e.older(s); ok {
		rec.Links[recent.Edge] = link(recent)
	}

	e.childLinks(s, rec, resource, link)
	e.relatedLinks(s, rec, resource, ev, link)

	return rec
}

type visit struct {
	started  time.Time
	request  Request
	event    Event
	response Response
	finished bool
}

func (e *Engine) serveDecoy(ctx context.Context, r Request, m Metadata, id, name string, cont bool) (Response, bool) {
	v := visit{started: time.Now(), request: r, event: e.visitEvent(r, m, id), response: e.response(429)}
	e.processVisit(ctx, &v, name, cont)

	return v.response, true
}

func (e *Engine) processVisit(ctx context.Context, visitState *visit, name string, cont bool) {
	defer func() {
		if recover() != nil {
			visitState.response.Status = http.StatusInternalServerError
			visitState.response.Body = nil
			visitState.event.Kind = eventRenderFailed
		}

		if !visitState.finished {
			e.finish(visitState.request, &visitState.response)
		}

		e.completeVisit(ctx, visitState)
	}()

	e.admit(ctx, visitState, name, cont)
}

func (e *Engine) visitEvent(r Request, metadata Metadata, id string) Event {
	agent := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return ' '
		}

		return r
	}, metadata.UserAgent[:min(128, len(metadata.UserAgent))])

	return Event{
		ClientID: id, Kind: eventRateLimited, Timestamp: e.now().UTC(),
		Method: observedMethod(r.Method), UserAgent: strings.Clone(strings.TrimSpace(agent)),
	}
}

func (e *Engine) completeVisit(ctx context.Context, current *visit) {
	ev, out, r := &current.event, &current.response, current.request
	if out.Status >= 500 && ev.Kind != eventLinkStoreFailed {
		ev.Kind = eventRenderFailed
	}

	ev.Status = out.Status
	ev.Bytes = len(out.Body)
	ev.Duration = time.Since(current.started)

	ev.Inflight = len(e.slots)
	e.track(ctx, ev)

	if ev.Kind == "discovery" && out.Status == 200 ||
		ev.Kind == "method_not_allowed" && ev.Route != "" && r.Method != http.MethodOptions {
		e.react(ctx, *ev)
	}

	e.observe(ctx, *ev)
}

func (e *Engine) admit(ctx context.Context, visitState *visit, name string, cont bool) {
	ev, out := &visitState.event, &visitState.response

	client, reason := e.reserve(ev.ClientID, visitState.started)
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

	e.handleVisit(ctx, visitState, name, cont)
}

func (e *Engine) offerToken(s state, r Request, id, mime string) bool {
	return e.tokens[s.N] && s.R == e.catalog[s.N].Spec.Entry &&
		r.Method == http.MethodGet && id != "" && mime != "application/vnd.oai.openapi+json"
}

func (e *Engine) rejectMethod(v *visit, cont bool, name string) bool {
	ev, out, r := &v.event, &v.response, v.request
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		out.Status = 405
		out.Headers["Allow"] = "GET, HEAD"

		ev.Kind = "method_not_allowed"
		if !cont {
			ev.Route = strings.Clone(strings.TrimPrefix(r.Path, e.base+"/"))
			ev.Scenario = name
			ev.Resource = e.catalog[name].Spec.Entry
		}

		return true
	}

	return false
}

func (e *Engine) handleVisit(ctx context.Context, visitState *visit, name string, cont bool) {
	if e.rejectMethod(visitState, cont, name) {
		return
	}

	r, out := visitState.request, &visitState.response

	linkCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()

	var (
		s  state
		ok bool
	)
	if cont {
		s, ok = e.resumeJourney(linkCtx, visitState)
	} else {
		s, ok = e.startJourney(ctx, linkCtx, visitState, name)
	}

	if !ok {
		return
	}

	rec, ok := e.visitRecord(linkCtx, s, visitState)
	if !ok {
		return
	}

	token := e.renderVisit(s, visitState, rec)
	if token != "" {
		e.finish(r, out)

		visitState.finished = true
		e.registerToken(ctx, s, visitState, rec, token)
	}
}

func (e *Engine) resumeJourney(linkCtx context.Context, v *visit) (state, bool) {
	ev, out, r := &v.event, &v.response, v.request

	s, ok, err := e.resolveLink(linkCtx, strings.TrimPrefix(r.Path, e.Prefix()))
	if err != nil {
		out.Status = 503
		ev.Kind = eventLinkStoreFailed

		return state{}, false
	}

	if !ok {
		out.Status = 404
		ev.Kind = "invalid_reference"

		return state{}, false
	}

	if time.Now().Unix() >= s.Exp {
		out.Status = 404
		ev.Kind = "expired"

		return state{}, false
	}

	ev.Kind = "exploration"

	const sustainedDepth, deepDepth = 3, 10
	if s.Depth >= sustainedDepth {
		ev.Kind = "sustained_exploration"
	}

	if s.Depth >= deepDepth {
		ev.Kind = "deep_exploration"
	}

	return s, true
}

func (e *Engine) startJourney(ctx, linkCtx context.Context, v *visit, name string) (state, bool) {
	ev, out, r, id := &v.event, &v.response, v.request, v.event.ClientID

	var s state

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

	s.ID = enc().EncodeToString(randomID[:])
	s.N = name
	s.Seed = enc().EncodeToString(sign(e.secret, "record/"+r.Path+"/"+e.previewSeed))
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
			ev.Kind = eventLinkStoreFailed

			return state{}, false
		}
	}

	ev.Kind = "discovery"

	return s, true
}

func (e *Engine) visitRecord(linkCtx context.Context, s state, v *visit) (Record, bool) {
	ev, out := &v.event, &v.response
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

	rec := e.record(s, ev, link)
	if mem, ok := e.links.(*memoryState); ok && !e.stateless && len(rec.Links)+1 > mem.capacity {
		out.Status = 503
		ev.Kind = eventLinkStoreFailed

		return rec, false
	}

	for _, url := range rec.Links {
		if url == "" {
			out.Status = 503
			ev.Kind = eventLinkStoreFailed

			return rec, false
		}
	}

	return rec, true
}

func (e *Engine) renderVisit(s state, v *visit, rec Record) string {
	ev, out, r, id := &v.event, &v.response, v.request, v.event.ClientID

	mime := e.mediaType(r.Accept)
	if path.Base(r.Path) == "openapi.json" {
		mime = "application/vnd.oai.openapi+json"
	}

	var token string
	if e.offerToken(s, r, id, mime) {
		token = e.credential(s, id)
		rec.Fields["api_key"] = token
	}

	body, err := e.renderers[mime](rec)
	if err != nil || len(body) > e.budget.MaxResponseBytes {
		out.Status = 503
		ev.Kind = eventRenderFailed

		return ""
	}

	out.Status = 200
	out.Body = body
	out.ContentType = mime

	return token
}

func (e *Engine) registerToken(ctx context.Context, s state, v *visit, rec Record, token string) {
	out, id := &v.response, v.event.ClientID
	// A response hook can suppress the credential or turn success into an error.

	if !bytes.Contains(out.Body, []byte(token)) {
		return
	}

	if out.Status != http.StatusOK {
		// A status-only override must not expose an unregistered credential.
		out.Body = nil

		return
	}

	if e.issue(ctx, s, id) != "" {
		return
	}

	if e.customize != nil {
		// Do not repeat a host hook or leak a credential we could not register.
		*out = e.response(503)

		return
	}

	delete(rec.Fields, "api_key")

	body, err := e.renderers[out.ContentType](rec)
	if err != nil || len(body) > e.budget.MaxResponseBytes || bytes.Contains(body, []byte(token)) {
		*out = e.response(503)

		return
	}

	out.Body = body
}

func (e *Engine) nextRecord(s state) state {
	next := s
	next.Edge = nextEdge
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

	return next
}

func (e *Engine) childLinks(s state, rec Record, resource Resource, link func(state) string) {
	for label, relation := range resource.Relations {
		if resource.Entity == entityDepartment && label == "teams" && rec.Fields["status"] == "vacant" {
			continue
		}

		child := s

		child.Edge = label
		child.R = relation.Resource
		child.Page = e.entityIndex(resource.Entity, e.catalog[s.N].Spec.Resources[relation.Resource].Entity, s.Page)

		if relation.Cardinality == "one" && resource.Entity == "" {
			child.Page = 0
		}

		rec.Links[label] = link(child)
	}
}

func (e *Engine) relatedLinks(s state, rec Record, resource Resource, ev *Event, link func(state) string) {
	target, ok := e.related(s)
	if !ok {
		return
	}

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
		name, label, _ := strings.Cut(dst, ".")
		if !e.enabled[name] || name == target.N && label == target.R {
			continue
		}

		ev.Offered = append(ev.Offered, name)
		other := s
		other.N, other.R = name, label
		other.Page = e.recordIndex(s, resource.Entity, e.catalog[name].Spec.Resources[label].Entity)
		other.Edge = name + "." + label
		rec.Links[other.Edge] = link(other)
	}
}

// A panicking host callback must not interrupt an unrelated request.
func recoverCallback() {
	if recover() != nil {
		return
	}
}
