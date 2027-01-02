package utgard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/bpradana/utgard/internal/recordid"
)

const (
	minSecretLength  = 32
	ipv6NetworkBits  = 64
	maxRecordsOfKind = recordid.MaxIndex + 1
)

var (
	errSecret       = errors.New("secret must have at least 32 random bytes")
	errNoDecoys     = errors.New("at least one decoy is required")
	errDecoyID      = errors.New("decoy ID must be unique and not 0")
	errRequires     = errors.New("no other decoy or trap issues the required key")
	errCycle        = errors.New("no visitor can reach the keys of these decoys, because they only require each other")
	errIdentify     = errors.New("a Decide function requires an Identify function")
	errLimits       = errors.New("limits must not be negative")
	errTooManyItems = errors.New("record count exceeds 56 bits")
)

// Config configures an Engine. Secret and Decoys are required.
type Config struct {
	// Secret is at least 32 random bytes. Use the same secret on every replica.
	Secret []byte
	// PreviousSecrets still decode IDs and keys after a rotation. New IDs and keys use Secret.
	PreviousSecrets [][]byte
	// Decoys lists the routes to own. There are no default routes.
	Decoys []Decoy
	// Profile makes responses look like the host application.
	Profile HostProfile
	// Source supplies the records. Nil uses the builtin package.
	Source Source
	// Observer receives events from a bounded queue, one at a time. Nil discards them.
	Observer Observer
	// Traps adds routes that write their own responses.
	Traps []Trap
	// Decide returns what to do with a client after a signal. Nil only observes. It needs Identify, because a wrong
	// reference would block the wrong client. It runs outside the request, so it affects the client's next one.
	Decide func(context.Context, Event) Decision
	// Store shares tracking and decisions between replicas. Nil keeps them in this process.
	Store Store
	// Limits bounds memory use.
	Limits Limits
	// Identify returns a reference for the client. Nil uses the peer address, grouped by /64 for IPv6.
	// Behind a proxy, every client shares the peer address, so set Identify there.
	Identify func(*http.Request) string
}

// Limits bounds memory use. Zero values use the defaults.
type Limits struct {
	// Clients is the number of clients to remember. When it is reached, the engine forgets the client it saw least
	// recently. Default 65,536.
	Clients int
	// Events is the number of events that may wait for the observer. Critical events have a second queue of this
	// size. When a queue is full, new events are dropped and counted in Stats. Default 1,024.
	Events int
}

// Decoy is one fictional collection. It owns Path, and the paths one segment below it that are shaped like a record
// ID. Any other path below it stays with the host, so a real route such as Path+"/login" keeps working.
type Decoy struct {
	// Path is a literal path such as "/api/admin/users".
	Path string
	// Kind is a record kind of the Source.
	Kind string
	// ID identifies this decoy in keys and events. Never reuse an ID for another decoy.
	ID uint16
	// Requires is the ID of the decoy whose key unlocks this one. 0 leaves it open.
	Requires uint16
	// Issues adds a different key to each single record. The list does not show the keys.
	Issues bool
	// Tree also owns every path below Path. Unknown paths return the normal 404 and send an event. Use it only where
	// the host has no routes.
	Tree bool
	// EnvelopeFields replaces Envelope.Fields of the profile for this decoy. Nil uses the profile.
	EnvelopeFields json.RawMessage
}

func (c Config) validate() error {
	if c.Limits.Events < 0 || c.Limits.Clients < 0 {
		return errLimits
	}

	if c.Decide != nil && c.Identify == nil {
		return errIdentify
	}

	err := c.validateSecrets()
	if err != nil {
		return err
	}

	err = c.validateDecoys()
	if err != nil {
		return err
	}

	err = c.Profile.validate()
	if err != nil {
		return fmt.Errorf("host profile: %w", err)
	}

	return nil
}

func (c Config) validateSecrets() error {
	for _, secret := range append([][]byte{c.Secret}, c.PreviousSecrets...) {
		if len(secret) < minSecretLength {
			return errSecret
		}
	}

	return nil
}

func (c Config) validateDecoys() error {
	if len(c.Decoys) == 0 {
		return errNoDecoys
	}

	issues, err := keyIssuers(c.Decoys)
	if err != nil {
		return err
	}

	for _, decoy := range c.Decoys {
		if decoy.Requires != 0 && !c.issued(decoy.Requires, issues) {
			return fmt.Errorf("%s requires %d: %w", decoy.Path, decoy.Requires, errRequires)
		}
	}

	// A trap can issue the key of any decoy, even one in a cycle.
	locked := unreachable(c.Decoys)
	if len(c.Traps) == 0 && len(locked) > 0 {
		return fmt.Errorf("%s: %w", strings.Join(locked, ", "), errCycle)
	}

	return nil
}

// issued reports whether a decoy or a trap can show the key of a decoy.
func (c Config) issued(decoy uint16, issues map[uint16]bool) bool {
	issuer, known := issues[decoy]

	return issuer || known && len(c.Traps) > 0
}

// unreachable returns the paths of decoys that no visitor can open. It opens decoys until no new key turns up.
func unreachable(decoys []Decoy) []string {
	keys := map[uint16]bool{0: true} // An open decoy requires 0.
	locked := slices.Clone(decoys)

	for before := -1; before != len(locked); {
		before = len(locked)
		locked = slices.DeleteFunc(locked, func(decoy Decoy) bool {
			if !keys[decoy.Requires] {
				return false
			}

			if decoy.Issues {
				keys[decoy.ID] = true
			}

			return true
		})
	}

	paths := make([]string, len(locked))
	for index, decoy := range locked {
		paths[index] = decoy.Path
	}

	return paths
}

// keyIssuers maps every decoy ID to whether that decoy issues a key.
func keyIssuers(decoys []Decoy) (map[uint16]bool, error) {
	issues := make(map[uint16]bool, len(decoys))

	for _, decoy := range decoys {
		_, repeated := issues[decoy.ID]
		if repeated || decoy.ID == 0 {
			return nil, fmt.Errorf("%s, ID %d: %w", decoy.Path, decoy.ID, errDecoyID)
		}

		issues[decoy.ID] = decoy.Issues
	}

	return issues, nil
}

func validateKinds(decoys []Decoy, source Source) error {
	for _, decoy := range decoys {
		count, err := source.Count(decoy.Kind)
		if err != nil {
			return fmt.Errorf("count %q for %s: %w", decoy.Kind, decoy.Path, err)
		}

		if count > maxRecordsOfKind {
			return fmt.Errorf("%q: %w", decoy.Kind, errTooManyItems)
		}
	}

	return nil
}

func (c Config) warnings() []string {
	var found []string

	if c.Profile.isZero() {
		found = append(found, "Profile is empty: decoys return plain JSON that may not match the host")
	}

	if c.Observer == nil {
		found = append(found, "Observer is nil: detections are discarded")
	}

	return found
}

func peerNetwork(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return ""
	}

	address := peer.Addr().Unmap().WithZone("")
	if address.Is4() {
		return address.String()
	}

	return netip.PrefixFrom(address, ipv6NetworkBits).Masked().String()
}
