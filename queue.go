package utgard

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

const defaultQueuedEvents = 1024

// queue delivers events to the observer from one goroutine, so a slow observer never delays a request. Critical events
// have their own lane of the same size and are delivered first.
type queue struct {
	observer Observer
	critical chan Event
	ordinary chan Event
	dropped  atomic.Uint64

	lock   sync.RWMutex // Guards closed, and keeps send from using a closed channel.
	closed bool

	ctx    context.Context //nolint:containedctx // Ends the delivery that is running when Close gives up.
	cancel context.CancelFunc
	done   chan struct{}
}

func newQueue(observer Observer, size int) *queue {
	ctx, cancel := context.WithCancel(context.Background())
	events := &queue{
		observer: observer,
		critical: make(chan Event, size),
		ordinary: make(chan Event, size),
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
	}

	go events.run()

	return events
}

// send never blocks. It drops and counts the event when its lane is full or the queue is closed.
func (q *queue) send(event Event) {
	lane := q.ordinary
	if event.Critical {
		lane = q.critical
	}

	q.lock.RLock()
	defer q.lock.RUnlock()

	if q.closed {
		q.dropped.Add(1)

		return
	}

	select {
	case lane <- event:
	default:
		q.dropped.Add(1)
	}
}

// close stops new events and waits until the queued ones are delivered or ctx ends.
func (q *queue) close(ctx context.Context) error {
	q.lock.Lock()
	if !q.closed {
		q.closed = true
		close(q.critical)
		close(q.ordinary)
	}
	q.lock.Unlock()

	defer q.cancel()

	select {
	case <-q.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("deliver queued events: %w", ctx.Err())
	}
}

func (q *queue) run() {
	defer close(q.done)

	for {
		event, ok := q.next()
		if !ok {
			return
		}

		if q.ctx.Err() != nil {
			q.dropped.Add(1)

			continue
		}

		q.deliver(event)
	}
}

// next prefers the critical lane. Both lanes close together, so a closed lane means only the other can hold events.
func (q *queue) next() (Event, bool) {
	select {
	case event, ok := <-q.critical:
		return q.orElse(event, ok, q.ordinary)
	default:
	}

	select {
	case event, ok := <-q.critical:
		return q.orElse(event, ok, q.ordinary)
	case event, ok := <-q.ordinary:
		return q.orElse(event, ok, q.critical)
	}
}

func (q *queue) orElse(event Event, ok bool, other <-chan Event) (Event, bool) {
	if !ok {
		event, ok = <-other
	}

	return event, ok
}

func (q *queue) deliver(event Event) {
	defer ignorePanic()

	q.observer.Observe(q.ctx, event)
}
