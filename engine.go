// Package utgard serves fictional API routes beside a real application and reports the visitors who use them.
//
// Requests for any other path go to the real handler unchanged.
package utgard

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bpradana/utgard/builtin"
	"github.com/bpradana/utgard/internal/decoykey"
	"github.com/bpradana/utgard/internal/recordid"
	"github.com/bpradana/utgard/internal/route"
)

// Engine serves decoys. It is safe for concurrent use.
type Engine struct {
	decoys   []Decoy
	routes   *route.Table
	ids      *recordid.Codec
	keys     *decoykey.Codec
	source   Source
	profile  HostProfile
	list     ListShape
	errors   map[int]ErrorResponse
	wrappers map[uint16]envelope // By decoy ID.
	detector *detector           // Nil without an observer and Decide.
	requests atomic.Uint64
	trapOf   []ownedTrap // One per trap path, in the order of the route table after the decoys.
	paths    []string
	identify func(*http.Request) string
	warnings []string
}

// response is complete before the first byte is written, so a failure can still become a 404.
type response struct {
	status   int
	headers  map[string]string
	body     []byte
	record   string // See observation.
	nonsense bool
	private  bool // A shared cache must not store it.
}

// Stats counts what the engine could not do.
type Stats struct {
	// DroppedEvents is the number of events that never reached the observer.
	DroppedEvents uint64
	// DroppedCritical is the part of DroppedEvents that was critical, such as the use of a decoy key.
	DroppedCritical uint64
	// Degraded is true while the Store fails and tracking is local.
	Degraded bool
}

// visit is one request to an owned path.
type visit struct {
	decoy  Decoy
	match  route.Match
	key    decoykey.Key
	hasKey bool
}

// New validates cfg and returns an engine. Call Close when the engine is no longer needed.
func New(cfg Config) (*Engine, error) {
	err := cfg.validate()
	if err != nil {
		return nil, err
	}

	engine := &Engine{
		decoys:   slices.Clone(cfg.Decoys),
		source:   cfg.Source,
		profile:  cfg.Profile,
		list:     cfg.Profile.List.withDefaults(cfg.Profile),
		identify: cfg.Identify,
		warnings: cfg.warnings(),
	}

	err = engine.prepare(cfg)
	if err != nil {
		return nil, err
	}

	if cfg.Observer != nil || cfg.Decide != nil {
		engine.detector, err = newDetector(cfg)
		if err != nil {
			return nil, err
		}
	}

	return engine, nil
}

// Routes lists every owned path in order. {id} stands for a segment shaped like a record ID, and {path...} for
// everything below a tree.
func (e *Engine) Routes() []string {
	return slices.Clone(e.paths)
}

// Warnings lists settings that weaken realism or detection.
func (e *Engine) Warnings() []string {
	return slices.Clone(e.warnings)
}

// Stats returns counters since New.
func (e *Engine) Stats() Stats {
	if e.detector == nil {
		return Stats{}
	}

	return e.detector.stats()
}

// Close delivers the queued events and stops the observer. It returns an error when ctx ends first. Decoys keep
// answering after Close, but their events are dropped.
func (e *Engine) Close(ctx context.Context) error {
	if e.detector == nil {
		return nil
	}

	return e.detector.close(ctx)
}

// Middleware serves decoys and passes every other request to next exactly once, unless
// a Decision refuses it.
func (e *Engine) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		match, owned := e.match(r)
		if owned {
			e.serve(w, r, match)

			return
		}

		refused := e.inspect(r)
		if refused != 0 {
			e.write(w, r, e.refused(refused))

			return
		}

		next.ServeHTTP(w, r)
	})
}

func (e *Engine) prepare(cfg Config) error {
	err := e.prepareCodecs(cfg)
	if err != nil {
		return err
	}

	e.errors, err = cfg.Profile.errorResponses()
	if err != nil {
		return fmt.Errorf("host profile: %w", err)
	}

	e.wrappers, err = cfg.envelopes()
	if err != nil {
		return err
	}

	owned, err := e.ownTraps(cfg, e.ownDecoys())
	if err != nil {
		return err
	}

	slices.Sort(e.paths)

	e.routes, err = route.New(owned, e.ids.Shaped)
	if err != nil {
		return fmt.Errorf("decoy and trap routes: %w", err)
	}

	if e.identify == nil {
		e.identify = peerNetwork
	}

	return validateKinds(e.decoys, e.source)
}

// ownDecoys returns the routes of the decoys and adds them to paths.
func (e *Engine) ownDecoys() []route.Collection {
	owned := make([]route.Collection, len(e.decoys))
	for i, decoy := range e.decoys {
		owned[i] = route.Collection{Path: decoy.Path, Tree: decoy.Tree}
		e.paths = append(e.paths, decoy.Path, decoy.Path+"/{id}")

		if decoy.Tree {
			e.paths = append(e.paths, decoy.Path+"/{path...}")
		}
	}

	return owned
}

func (e *Engine) prepareCodecs(cfg Config) error {
	var err error

	e.ids, err = recordid.New(cfg.Profile.recordIDs(), cfg.Secret, cfg.PreviousSecrets...)
	if err != nil {
		return fmt.Errorf("prepare record IDs: %w", err)
	}

	e.keys, err = decoykey.New(cfg.Secret, cfg.PreviousSecrets...)
	if err != nil {
		return fmt.Errorf("prepare decoy keys: %w", err)
	}

	return e.prepareDefaults(cfg)
}

func (e *Engine) prepareDefaults(cfg Config) error {
	var err error

	if e.profile.KeyPrefix == "" {
		e.profile.KeyPrefix, err = defaultKeyPrefix(cfg.Secret)
		if err != nil {
			return err
		}
	}

	if e.source != nil {
		return nil
	}

	e.source, err = builtin.New(cfg.Secret)
	if err != nil {
		return fmt.Errorf("prepare builtin source: %w", err)
	}

	return nil
}

// match reports whether a decoy owns the request. A panic here leaves the request to the real handler.
func (e *Engine) match(r *http.Request) (match route.Match, owned bool) { //nolint:nonamedreturns // Set by recover.
	defer func() {
		if recover() != nil {
			match, owned = route.Match{}, false
		}
	}()

	// The path is decoded. Routers disagree about an encoded slash, so leave those paths to the host.
	if !strings.Contains(strings.ToUpper(r.URL.RawPath), "%2F") {
		match, owned = e.routes.Match(r.URL.Path)
	}

	return match, owned
}

// inspect checks a request to a real route. It returns the status of a refused request, or 0. A panic refuses nothing.
func (e *Engine) inspect(r *http.Request) (refused int) { //nolint:nonamedreturns // Set by recover.
	defer func() {
		if recover() != nil {
			refused = 0
		}
	}()

	refused = e.enforce(r)

	key, found := e.findKey(r)
	if found {
		e.report(r, visit{key: key, hasKey: true}, response{status: refused})
	}

	return refused
}

// enforce applies the active decision for the client. Without Decide it costs nothing.
func (e *Engine) enforce(r *http.Request) int {
	if e.detector == nil || e.detector.enforcer == nil {
		return 0
	}

	return e.detector.enforcer.refusal(e.client(r))
}

func (e *Engine) serve(w http.ResponseWriter, r *http.Request, match route.Match) {
	if match.Index >= len(e.decoys) {
		e.serveTrap(w, r, e.trapOf[match.Index-len(e.decoys)])

		return
	}

	current := visit{decoy: e.decoys[match.Index], match: match}
	current.key, current.hasKey = e.findKey(r)
	reply := e.respond(r, current)

	e.write(w, r, reply)
	e.report(r, current, reply)
}

// respond turns every failure, including a panic in the source, into the normal 404.
func (e *Engine) respond(r *http.Request, current visit) (reply response) { //nolint:nonamedreturns // Set by recover.
	defer func() {
		if recover() != nil {
			reply = e.failure(http.StatusNotFound)
		}
	}()

	enforced := e.enforce(r)

	refused := cmp.Or(enforced, current.refusal(r.Method, time.Now()))
	if refused != 0 {
		reply = e.failure(refused)
		reply.nonsense = current.match.Unknown
		reply.private = enforced != 0

		return reply
	}

	reply, err := e.render(r, current)
	if err != nil {
		return e.failure(http.StatusNotFound)
	}

	return reply
}

// refusal returns the error status of a request that may not see records, or 0.
func (v visit) refusal(method string, now time.Time) int {
	switch {
	case v.match.Unknown:
		return http.StatusNotFound
	case method != http.MethodGet && method != http.MethodHead:
		return http.StatusMethodNotAllowed
	case v.decoy.Requires != 0 && !v.unlocked(now):
		return http.StatusUnauthorized
	default:
		return 0
	}
}

// unlocked accepts a key of the required decoy from the current or the previous window.
func (v visit) unlocked(now time.Time) bool {
	window := decoykey.Window(now)

	return v.hasKey && v.key.Decoy == v.decoy.Requires && (v.key.Window == window || v.key.Window+1 == window)
}

func (e *Engine) render(r *http.Request, current visit) (response, error) {
	kind, wrapper := current.decoy.Kind, e.wrappers[current.decoy.ID]

	count, err := e.source.Count(kind)
	if err != nil {
		return response{}, fmt.Errorf("count %s: %w", kind, err)
	}

	if !current.match.Item {
		body, err := e.renderList(kind, wrapper.list, count, e.list.parsePage(r.URL.Query()))

		return response{status: http.StatusOK, body: body}, err
	}

	index, ok := e.ids.Decode(kind, current.match.ID, count)
	if !ok {
		reply := e.failure(http.StatusNotFound)
		reply.nonsense = true

		return reply, nil
	}

	key := ""
	if current.decoy.Issues {
		key = e.issue(current.decoy.ID, index)
	}

	body, err := e.appendRecord(nil, kind, index, key)
	if err != nil {
		return response{}, err
	}

	return response{
		status: http.StatusOK, body: wrapper.wrapRecord(body), record: fmt.Sprint(kind, " ", index), private: key != "",
	}, nil
}

func (e *Engine) issue(decoy uint16, index uint64) string {
	return e.profile.KeyPrefix + e.keys.Encode(decoykey.Key{
		Decoy:  decoy,
		Window: decoykey.Window(time.Now()),
		Record: uint32(index), //nolint:gosec // The low bits are enough to trace the record.
	})
}

func (e *Engine) failure(status int) response {
	custom := e.errors[status]

	return response{status: status, headers: custom.Headers, body: []byte(custom.Body)}
}

// refused answers a client that a Decision refuses.
func (e *Engine) refused(status int) response {
	reply := e.failure(status)
	reply.private = true

	return reply
}

// keepPrivate stops shared caches from storing a response, unless the profile already does. A cached refusal would
// reach every visitor of a real route, and a cached key would reach visitors who never touched the decoy.
func keepPrivate(header http.Header) {
	current := strings.ToLower(header.Get("Cache-Control"))
	for _, directive := range []string{"no-store", "no-cache", "private"} {
		if strings.Contains(current, directive) {
			return
		}
	}

	header.Set("Cache-Control", "no-store")
}

// writeHeaders sets the headers that every owned path shares. Extra headers win.
func (e *Engine) writeHeaders(w http.ResponseWriter, r *http.Request, extra map[string]string) {
	header := w.Header()
	header.Set("Content-Type", e.profile.mediaType(r.Header.Get("Accept")))

	for _, headers := range []map[string]string{e.profile.Headers, extra} {
		for name, value := range headers {
			header.Set(name, value)
		}
	}
}

func (e *Engine) write(w http.ResponseWriter, r *http.Request, reply response) {
	e.writeHeaders(w, r, reply.headers)

	header := w.Header()
	if reply.private {
		keepPrivate(header)
	}

	header.Set("Content-Length", strconv.Itoa(len(reply.body)))

	if reply.status == http.StatusMethodNotAllowed && header.Get("Allow") == "" {
		header.Set("Allow", "GET, HEAD")
	}

	w.WriteHeader(reply.status)

	if r.Method != http.MethodHead {
		// A failed write means the client left. There is nothing else to send.
		_, _ = w.Write(reply.body) //nolint:errcheck // See above.
	}
}

// report queues what one request showed.
func (e *Engine) report(r *http.Request, current visit, reply response) {
	if e.detector == nil {
		return
	}

	event := e.newEvent(r, "")
	event.Decoy, event.Kind, event.Status = current.decoy.ID, current.decoy.Kind, reply.status

	if current.hasKey {
		event.Signal, event.Critical, event.Key = SignalDecoyKeyUsed, true, origin(current.key)
	}

	e.send(observation{
		event: event, touch: current.decoy.ID != 0, record: reply.record, nonsense: reply.nonsense,
	})
}

func (e *Engine) newEvent(r *http.Request, signal Signal) Event {
	return Event{Time: time.Now().UTC(), Signal: signal, Method: knownMethod(r.Method), Client: e.client(r)}
}

// knownMethod hides invented methods, because their text comes from the visitor.
func knownMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodOptions, http.MethodConnect, http.MethodTrace, "QUERY":
		return method
	default:
		return "other"
	}
}

func (e *Engine) send(seen observation) {
	if e.detector == nil {
		return
	}

	seen.number = e.requests.Add(1)
	e.detector.inbox.Send(seen, seen.event.Critical)
}

// client returns an empty reference when Identify panics, so the event is still sent.
func (e *Engine) client(r *http.Request) string {
	defer ignorePanic()

	return e.identify(r)
}

func ignorePanic() {
	_ = recover() //nolint:errcheck // The caller continues without the optional result.
}
