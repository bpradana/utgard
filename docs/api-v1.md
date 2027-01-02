# Proposed v1 public API

Status: approved by the owner on 2027-01-02. M2 changed `ErrorResponse`, `ListShape.Bare`, `Casing` and `IDStyle`; see
`docs/decisions.md`. Comments mark the milestone that adds a part. Parts
without a mark exist now. `New` has no placeholder fields, so an unfinished option cannot be set by mistake.

```go
package utgard

type Config struct {
	Secret          []byte   // At least 32 random bytes.
	PreviousSecrets [][]byte // Decode only.
	Decoys          []Decoy
	Profile         HostProfile
	Source          Source // Nil: builtin.
	Observer        Observer
	Identify        func(*http.Request) string            // Nil: peer IPv4 address or IPv6 /64.
	Traps           []Trap                                // M3
	Decide          func(context.Context, Event) Decision // M3. Nil: observe only.
	Limits          Limits
	Store           Store                                 // M3. Nil: bounded memory.
}

type Decoy struct {
	Path     string
	Kind     string
	ID       uint16
	Requires uint16
	Issues   bool
	Tree     bool
}

type HostProfile struct {
	Headers    map[string]string
	KeyPrefix  string // Empty: derived from the secret, such as "krv_live_".
	KeyQuery   []string
	Errors     map[int]ErrorResponse // 401, 403, 404, 405 and 429.
	List       ListShape
	Casing     Casing
	IDs        IDFormat
	MediaTypes []string // JSON types. Nil: application/json.
}

type ErrorResponse struct {
	Headers map[string]string
	Body    string
}

// ListShape names the envelope fields and query parameters of a list. "meta.total" is a nested name.
type ListShape struct {
	Bare                    bool // An array without an envelope.
	Data, Page, Size, Total string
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
	Method   string
	Status   int // 0 when the request went to the real handler.
	Client   string
	Key      KeyOrigin
}

type KeyOrigin struct {
	Decoy  uint16
	Window uint32
	Record uint32 // Low 32 bits of the record index.
}

type Signal string

const (
	SignalDecoyKeyUsed  Signal = "decoy_key_used"
	SignalFirstTouch    Signal = "first_touch"               // M3
	SignalExploration   Signal = "exploration"               // M3
	SignalNonsenseProbe Signal = "nonsense_probe"            // M3
	SignalBurst         Signal = "burst"                     // M3
	SignalKeyShared     Signal = "key_shared_across_clients" // M3
	SignalTrapStarted   Signal = "trap_started"              // M3
	SignalTrapWon       Signal = "trap_won"                  // M3
)

type Observer interface {
	Observe(ctx context.Context, event Event)
}

type ObserverFunc func(context.Context, Event)

func (f ObserverFunc) Observe(ctx context.Context, event Event) { f(ctx, event) }

// Decision enforces an action for one client. Throttle and Block need Until and a trusted Identify. (M3)
type Decision struct {
	Action Action
	Until  time.Time
}

type Action uint8 // M3

const (
	Observe Action = iota
	Throttle
	Block
)

// Limits bounds memory. Zero values use the defaults.
type Limits struct {
	Clients int // M3. Tracked clients. Default 65,536.
	Events  int // Queued events. Default 1,024, plus a reserved lane for critical events.
}

// Store shares tracking and decisions between replicas. Redis implements it. (M3)
type Store interface {
	// Add puts member in a small set and returns the set's size and whether member is new.
	Add(ctx context.Context, set, member string, ttl time.Duration) (size int, added bool, err error)
	Put(ctx context.Context, key, value string, ttl time.Duration) error
	Get(ctx context.Context, key string) (value string, found bool, err error)
}

// Trap owns extra paths and serves its own responses. (M3, used by M6)
type Trap interface {
	Paths() []string
	Serve(w http.ResponseWriter, r *http.Request, trap TrapContext)
}

// TrapContext never exposes the engine secret. (M3)
type TrapContext struct {
	Client   string
	Key      []byte                    // Derived for this trap only.
	Report   func(Signal)              // Sends trap_started or trap_won.
	DecoyKey func(uint16) (string, bool) // Issues the key of a decoy, false for an unknown ID.
}

func New(cfg Config) (*Engine, error)
func (e *Engine) Middleware(next http.Handler) http.Handler
func (e *Engine) Routes() []string
func (e *Engine) Warnings() []string
func (e *Engine) Stats() Stats
func (e *Engine) Close(ctx context.Context) error // Delivers the queued events.

// Stats reports dropped events and whether the Store has failed over to local tracking.
type Stats struct {
	DroppedEvents uint64
	Degraded      bool // M3
}
```
