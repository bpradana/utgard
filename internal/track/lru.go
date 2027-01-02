// Package track keeps a bounded amount of state about clients.
package track

import "container/list"

// LRU is a map with a maximum size. Every operation takes constant time. It is not safe for concurrent use.
type LRU[V any] struct {
	limit int
	order *list.List // Of *item[V], most recently used first.
	items map[string]*list.Element
}

type item[V any] struct {
	key   string
	value V
}

// NewLRU returns an empty map that holds at most limit entries.
func NewLRU[V any](limit int) *LRU[V] {
	return &LRU[V]{limit: limit, order: list.New(), items: map[string]*list.Element{}}
}

// Len returns the number of entries.
func (l *LRU[V]) Len() int {
	return len(l.items)
}

// Get returns an entry and marks it as recently used.
func (l *LRU[V]) Get(key string) (V, bool) {
	element, ok := l.items[key]
	if !ok {
		var none V

		return none, false
	}

	l.order.MoveToFront(element)

	return entry[V](element).value, true
}

// Put sets an entry and evicts the least recently used one when the map is full.
func (l *LRU[V]) Put(key string, value V) {
	element, ok := l.items[key]
	if ok {
		entry[V](element).value = value
		l.order.MoveToFront(element)

		return
	}

	if len(l.items) >= l.limit {
		oldest := l.order.Back()
		delete(l.items, entry[V](oldest).key)
		l.order.Remove(oldest)
	}

	l.items[key] = l.order.PushFront(&item[V]{key: key, value: value})
}

func entry[V any](element *list.Element) *item[V] {
	return element.Value.(*item[V]) //nolint:forcetypeassert,errcheck // Put is the only writer.
}
