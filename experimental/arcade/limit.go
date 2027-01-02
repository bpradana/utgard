package arcade

import (
	"sync"

	"golang.org/x/time/rate"

	"github.com/bpradana/utgard/internal/track"
)

const (
	requestsPerSecond = 5
	maxClients        = 16384
)

// limiter remembers a fixed number of clients and forgets the one it saw least recently.
type limiter struct {
	lock    sync.Mutex
	clients *track.LRU[*rate.Limiter]
}

func newLimiter() *limiter {
	return &limiter{clients: track.NewLRU[*rate.Limiter](maxClients)}
}

func (l *limiter) allow(client string) bool {
	l.lock.Lock()
	defer l.lock.Unlock()

	found, ok := l.clients.Get(client)
	if !ok {
		found = rate.NewLimiter(requestsPerSecond, requestsPerSecond)
		l.clients.Put(client, found)
	}

	return found.Allow()
}
