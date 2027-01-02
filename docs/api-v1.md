# Proposed v1 public API

Status: approved by the owner on 2027-01-02. Comments mark the milestone that adds a part. Parts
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
	Limits          Limits                                // M3
	Store           Store                                 // M3. Nil: bounded memory.
}

type Decoy struct {
	Path     string
	Kind     string
	ID       uint16
	Requires uint16
	Issues   bool
	Tree     bool // M2
}

type HostProfile struct {
	Headers    map[string]string
	KeyPrefix  string
	KeyQuery   []string
	Errors     map[int]string // JSON bodies for 401, 403, 404, 405 and 429.
	List       ListShape      // M2
	Casing     Casing         // M2
	IDs        IDFormat       // M2
	MediaTypes []string       // M2. Nil: application/json.
}

// ListShape names the envelope fields and query parameters of a list. Empty names use the defaults. (M2)
type ListShape struct {
	Data, Page, Size, Total string
	PageQuery, SizeQuery    string
}

type Casing uint8 // M2

const (
	SnakeCase Casing = iota
	CamelCase
)

// IDFormat selects UUID, integer or prefixed IDs. (M2)
type IDFormat struct {
	Style    IDStyle
	Prefixes map[string]string // By record kind, for prefixed IDs.
}

type IDStyle uint8 // M2

const (
	UUID IDStyle = iota
	Integer
	Prefixed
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

// Limits bounds memory. Zero values use the defaults. (M3)
type Limits struct {
	Clients int // Tracked clients. Default 65,536.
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
func (e *Engine) Stats() Stats                    // M3
func (e *Engine) Close(ctx context.Context) error // M3, drains the event queue.

// Stats reports dropped events and whether the Store has failed over to local tracking. (M3)
type Stats struct {
	DroppedEvents uint64
	Degraded      bool
}
```
