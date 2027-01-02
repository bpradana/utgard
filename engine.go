// Package utgard serves fictional API routes beside a real application and reports the visitors who use them.
//
// Requests for any other path go to the real handler unchanged.
package utgard

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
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
	errors   map[int]string
	observer Observer
	identify func(*http.Request) string
	warnings []string
}

// response is complete before the first byte is written, so a failure can still become a 404.
type response struct {
	status int
	body   []byte
}

// visit is one request to an owned path.
type visit struct {
	decoy  Decoy
	match  route.Match
	key    decoykey.Key
	hasKey bool
}

// New validates cfg and returns an engine.
func New(cfg Config) (*Engine, error) {
	err := cfg.validateSecrets()
	if err != nil {
		return nil, err
	}

	err = cfg.validateDecoys()
	if err != nil {
		return nil, err
	}

	engine := &Engine{
		decoys:   slices.Clone(cfg.Decoys),
		source:   cfg.Source,
		profile:  cfg.Profile,
		observer: cfg.Observer,
		identify: cfg.Identify,
		warnings: cfg.warnings(),
	}

	err = engine.prepare(cfg)
	if err != nil {
		return nil, err
	}

	return engine, nil
}

// Routes lists every owned path in order. {id} stands for a segment shaped like a record ID.
func (e *Engine) Routes() []string {
	paths := make([]string, 0, 2*len(e.decoys))
	for _, decoy := range e.decoys {
		paths = append(paths, decoy.Path, decoy.Path+"/{id}")
	}

	slices.Sort(paths)

	return paths
}

// Warnings lists settings that weaken realism or detection.
func (e *Engine) Warnings() []string {
	return slices.Clone(e.warnings)
}

// Middleware serves decoys and passes every other request to next exactly once.
func (e *Engine) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		match, owned := e.match(r)
		if owned {
			e.serve(w, r, match)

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

	e.errors, err = cfg.Profile.errorBodies()
	if err != nil {
		return err
	}

	paths := make([]string, len(e.decoys))
	for i, decoy := range e.decoys {
		paths[i] = decoy.Path
	}

	e.routes, err = route.New(paths, recordid.Shaped)
	if err != nil {
		return fmt.Errorf("decoy routes: %w", err)
	}

	if e.identify == nil {
		e.identify = peerNetwork
	}

	return validateKinds(e.decoys, e.source)
}

func (e *Engine) prepareCodecs(cfg Config) error {
	var err error

	e.ids, err = recordid.New(cfg.Secret, cfg.PreviousSecrets...)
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

	match, owned = e.routes.Match(r.URL.Path)
	if owned {
		return match, true
	}

	key, found := e.findKey(r)
	if found {
		e.report(r, visit{key: key, hasKey: true}, 0)
	}

	return route.Match{}, false
}

func (e *Engine) serve(w http.ResponseWriter, r *http.Request, match route.Match) {
	current := visit{decoy: e.decoys[match.Index], match: match}
	current.key, current.hasKey = e.findKey(r)
	reply := e.respond(r, current)

	e.write(w, r, reply)
	e.report(r, current, reply.status)
}

// respond turns every failure, including a panic in the source, into the normal 404.
func (e *Engine) respond(r *http.Request, current visit) (reply response) { //nolint:nonamedreturns // Set by recover.
	defer func() {
		if recover() != nil {
			reply = e.failure(http.StatusNotFound)
		}
	}()

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return e.failure(http.StatusMethodNotAllowed)
	}

	if current.decoy.Requires != 0 && !current.unlocked(time.Now()) {
		return e.failure(http.StatusUnauthorized)
	}

	body, err := e.render(r, current)
	if err != nil || body == nil {
		return e.failure(http.StatusNotFound)
	}

	return response{status: http.StatusOK, body: body}
}

// unlocked accepts a key of the required decoy from the current or the previous window.
func (v visit) unlocked(now time.Time) bool {
	window := decoykey.Window(now)

	return v.hasKey && v.key.Decoy == v.decoy.Requires && (v.key.Window == window || v.key.Window+1 == window)
}

// render returns a nil body when the record does not exist.
func (e *Engine) render(r *http.Request, current visit) ([]byte, error) {
	kind := current.decoy.Kind

	count, err := e.source.Count(kind)
	if err != nil {
		return nil, fmt.Errorf("count %s: %w", kind, err)
	}

	if !current.match.Item {
		return e.renderList(kind, count, parsePage(r.URL.Query()))
	}

	index, ok := e.ids.Decode(kind, current.match.ID)
	if !ok || index >= count {
		return nil, nil
	}

	key := ""
	if current.decoy.Issues {
		key = e.issue(current.decoy.ID, index)
	}

	return e.appendRecord(nil, kind, index, key)
}

func (e *Engine) issue(decoy uint16, index uint64) string {
	return e.profile.KeyPrefix + e.keys.Encode(decoykey.Key{
		Decoy:  decoy,
		Window: decoykey.Window(time.Now()),
		Record: uint32(index), //nolint:gosec // The low bits are enough to trace the record.
	})
}

func (e *Engine) failure(status int) response {
	return response{status: status, body: []byte(e.errors[status])}
}

func (e *Engine) write(w http.ResponseWriter, r *http.Request, reply response) {
	header := w.Header()
	for name, value := range e.profile.Headers {
		header.Set(name, value)
	}

	header.Set("Content-Type", "application/json")
	header.Set("Content-Length", strconv.Itoa(len(reply.body)))

	if reply.status == http.StatusMethodNotAllowed {
		header.Set("Allow", "GET, HEAD")
	}

	w.WriteHeader(reply.status)

	if r.Method != http.MethodHead {
		// A failed write means the client left. There is nothing else to send.
		_, _ = w.Write(reply.body) //nolint:errcheck // See above.
	}
}

// report sends one event. A panic in the observer never reaches the visitor or the host.
func (e *Engine) report(r *http.Request, current visit, status int) {
	if e.observer == nil {
		return
	}

	event := Event{
		Time:   time.Now().UTC(),
		Decoy:  current.decoy.ID,
		Kind:   current.decoy.Kind,
		Method: r.Method,
		Status: status,
		Client: e.client(r),
	}
	if current.hasKey {
		event.Signal, event.Critical = SignalDecoyKeyUsed, true
		event.Key = KeyOrigin{Decoy: current.key.Decoy, Window: current.key.Window, Record: current.key.Record}
	}

	defer ignorePanic()

	e.observer.Observe(r.Context(), event)
}

// client returns an empty reference when Identify panics, so the event is still sent.
func (e *Engine) client(r *http.Request) string {
	defer ignorePanic()

	return e.identify(r)
}

func ignorePanic() {
	_ = recover() //nolint:errcheck // The caller continues without the optional result.
}
