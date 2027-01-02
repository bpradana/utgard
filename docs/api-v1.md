# Approved v1 public API

Status: approved by the owner on 2027-01-02. The owner also approved the M2 changes to
`ErrorResponse`, `ListShape.Bare`, `Casing` and `IDStyle`. M3 added `Event.Operation`. M6 added `TrapContext.Refuse`. `Envelope`, `Decoy.EnvelopeFields` and `ListShape.Pages` were approved on 2027-01-02, after `v1.0.0-rc.2`. Everything below exists now. `New` has no placeholder fields, so an unfinished option cannot be set by mistake.

Package `utgard`:

```go
type Config struct {
	Secret          []byte   // At least 32 random bytes.
	PreviousSecrets [][]byte // Decode only.
	Decoys          []Decoy
	Profile         HostProfile
	Source          Source // Nil: builtin.
	Observer        Observer
	Identify        func(*http.Request) string            // Nil: peer IPv4 address or IPv6 /64.
	Traps           []Trap
	Decide          func(context.Context, Event) Decision // Nil: observe only. Needs Identify.
	Limits          Limits
	Store           Store // Nil: bounded memory.
}

type Decoy struct {
	Path     string
	Kind     string
	ID       uint16
	Requires uint16
	Issues   bool
	Tree     bool

	EnvelopeFields json.RawMessage // Replaces Envelope.Fields. Nil: the profile.
}

type HostProfile struct {
	Headers    map[string]string
	KeyPrefix  string // Empty: derived from the secret, such as "krv_live_".
	KeyQuery   []string
	Errors     map[int]ErrorResponse // 401, 403, 404, 405 and 429.
	List       ListShape
	Envelope   Envelope
	Casing     Casing
	IDs        IDFormat
	MediaTypes []string // JSON types. Nil: application/json.
}

type ErrorResponse struct {
	Headers map[string]string
	Body    string
}

// Envelope surrounds successful lists and single records. Errors and traps do not get it.
type Envelope struct {
	Fields json.RawMessage // A JSON object of constant fields, in order. Needs Record.
	Record string          // The field that holds a single record. Empty: no wrapper.
}

// ListShape names the envelope fields and query parameters of a list. "meta.total" is a nested name.
type ListShape struct {
	Bare                    bool // An array without an envelope.
	Data, Page, Size, Total string
	Pages                   string // The number of pages. No default.
	PageQuery, SizeQuery    string
}

type Casing string

const (
	SnakeCase Casing = "snake"
	CamelCase Casing = "camel"
)

type IDFormat struct {
	Style    IDStyle
	Prefixes map[string]string // By record kind, for prefixed IDs.
}

type IDStyle string

const (
	UUIDs       IDStyle = "uuid"
	IntegerIDs  IDStyle = "integer"
	PrefixedIDs IDStyle = "prefixed"
)

type Source interface {
	Count(kind string) (uint64, error)
	Record(kind string, index uint64) (Record, error)
}

type Record struct{ Fields []Field }

type Field struct {
	Name  string
	Value any
}

type Ref struct {
	Kind  string
	Index uint64
}

type Event struct {
	Time     time.Time
	Signal   Signal // Empty for an ordinary decoy request.
	Critical bool
	Decoy    uint16 // 0 on a real route.
	Kind     string
	Method   string // "other" for an invented one.
	Status   int // 0 when the request went to the real handler.
	Client   string
	Key      KeyOrigin
	Operation string // Shared by clients that used the same decoy key.
}

type KeyOrigin struct {
	Decoy  uint16
	Window uint32
	Record uint32 // Low 32 bits of the record index.
}

type Signal string

const (
	SignalDecoyKeyUsed  Signal = "decoy_key_used"
	SignalFirstTouch    Signal = "first_touch"
	SignalExploration   Signal = "exploration"
	SignalNonsenseProbe Signal = "nonsense_probe"
	SignalBurst         Signal = "burst"
	SignalKeyShared     Signal = "key_shared_across_clients"
	SignalTrapStarted   Signal = "trap_started"
	SignalTrapWon       Signal = "trap_won"
	SignalReleased      Signal = "client_released"
)

type Observer interface {
	Observe(ctx context.Context, event Event)
}

type ObserverFunc func(context.Context, Event)

func (f ObserverFunc) Observe(ctx context.Context, event Event) { f(ctx, event) }

// Decision enforces an action for one client. Throttle and Block need Until and a trusted Identify.
type Decision struct {
	Action Action
	Until  time.Time
}

type Action uint8

const (
	Observe Action = iota
	Throttle
	Block
)

// Limits bounds memory. Zero values use the defaults.
type Limits struct {
	Clients int  // Tracked clients. Default 65,536.
	Events  int // Queued events. Default 1,024, plus a reserved lane for critical events.
}

// Store shares tracking and decisions between replicas. Redis implements it.
type Store interface {
	// Add puts member in a small set and returns the set's size and whether member is new.
	Add(ctx context.Context, set, member string, ttl time.Duration) (size int, added bool, err error)
	Put(ctx context.Context, key, value string, ttl time.Duration) error
	Get(ctx context.Context, key string) (value string, found bool, err error)
}

// Trap owns extra paths and serves its own responses.
type Trap interface {
	Paths() []string
	Serve(w http.ResponseWriter, r *http.Request, trap TrapContext)
}

// TrapContext never exposes the engine secret.
type TrapContext struct {
	Client   string
	Key      []byte                    // Derived for this trap only.
	Report   func(Signal)              // Sends trap_started or trap_won.
	DecoyKey func(uint16) (string, bool) // Issues the key of a decoy, false for an unknown ID.
	Refuse   func(status int)            // Answers with an error page of the host profile.
}

func New(cfg Config) (*Engine, error)
func (e *Engine) Middleware(next http.Handler) http.Handler
func (e *Engine) Routes() []string
func (e *Engine) Warnings() []string
func (e *Engine) Stats() Stats
func (e *Engine) Close(ctx context.Context) error // Delivers the queued events.

// Both reach every replica that shares the Store, and return an error when the Store does not confirm.
func (e *Engine) Release(ctx context.Context, client string) error         // Ends the decision for one client.
func (e *Engine) SetEnforcement(ctx context.Context, enabled bool) error // Turns all Throttle and Block off or on.

// Stats reports dropped events and whether the Store has failed over to local tracking.
type Stats struct {
	DroppedEvents   uint64
	DroppedCritical uint64 // Part of DroppedEvents.
	Degraded        bool
}
```
