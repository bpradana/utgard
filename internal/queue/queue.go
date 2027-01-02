// Package queue hands work to one goroutine without ever blocking the sender.
package queue

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

// Queue has two lanes of the same size. Items in the critical lane are handled first.
type Queue[T any] struct {
	handle   func(context.Context, T)
	critical chan T
	ordinary chan T
	dropped  atomic.Uint64

	lock   sync.RWMutex // Guards closed, and keeps Send from using a closed channel.
	closed bool

	ctx    context.Context //nolint:containedctx // Ends the handler that is running when Close gives up.
	cancel context.CancelFunc
	done   chan struct{}
}

// New starts a queue. A panic in handle skips that item.
func New[T any](size int, handle func(context.Context, T)) *Queue[T] {
	ctx, cancel := context.WithCancel(context.Background()) //nolint:gosec // Close calls cancel.
	items := &Queue[T]{
		handle:   handle,
		critical: make(chan T, size),
		ordinary: make(chan T, size),
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
	}

	go items.run()

	return items
}

// Dropped returns the number of items that were not handled.
func (q *Queue[T]) Dropped() uint64 {
	return q.dropped.Load()
}

// Send never blocks. It drops and counts the item when its lane is full or the queue is closed.
func (q *Queue[T]) Send(item T, critical bool) {
	lane := q.ordinary
	if critical {
		lane = q.critical
	}

	q.lock.RLock()
	defer q.lock.RUnlock()

	if q.closed {
		q.dropped.Add(1)

		return
	}

	select {
	case lane <- item:
	default:
		q.dropped.Add(1)
	}
}

// Close stops new items and waits until the queued ones are handled or ctx ends.
func (q *Queue[T]) Close(ctx context.Context) error {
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
		return fmt.Errorf("drain queue: %w", ctx.Err())
	}
}

func (q *Queue[T]) run() {
	defer close(q.done)

	for {
		item, ok := q.next()
		if !ok {
			return
		}

		if q.ctx.Err() != nil {
			q.dropped.Add(1)

			continue
		}

		q.deliver(item)
	}
}

// next prefers the critical lane. Both lanes close together, so a closed lane means only the other can hold items.
func (q *Queue[T]) next() (T, bool) {
	select {
	case item, ok := <-q.critical:
		return orElse(item, ok, q.ordinary)
	default:
	}

	select {
	case item, ok := <-q.critical:
		return orElse(item, ok, q.ordinary)
	case item, ok := <-q.ordinary:
		return orElse(item, ok, q.critical)
	}
}

func orElse[T any](item T, ok bool, other <-chan T) (T, bool) {
	if !ok {
		item, ok = <-other
	}

	return item, ok
}

func (q *Queue[T]) deliver(item T) {
	defer func() {
		_ = recover() //nolint:errcheck // The next item is still worth handling.
	}()

	q.handle(q.ctx, item)
}
