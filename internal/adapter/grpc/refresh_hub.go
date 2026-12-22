package grpcadapter

import (
	"context"
	"sync"
)

// RefreshHub broadcasts collection/documentation change events to active gRPC WatchRefresh streams.
type RefreshHub[T any] struct {
	mu   sync.RWMutex
	subs map[uint64]chan T
	next uint64
}

func NewRefreshHub[T any]() *RefreshHub[T] {
	return &RefreshHub[T]{
		subs: make(map[uint64]chan T),
	}
}

// Subscribe registers a buffered event channel until ctx is done or the returned cleanup func runs.
func (h *RefreshHub[T]) Subscribe(ctx context.Context) (<-chan T, func()) {
	ch := make(chan T, 16)
	h.mu.Lock()
	h.next++
	id := h.next
	h.subs[id] = ch
	h.mu.Unlock()

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			h.mu.Lock()
			if existing, ok := h.subs[id]; ok {
				delete(h.subs, id)
				close(existing)
			}
			h.mu.Unlock()
		})
	}

	go func() {
		<-ctx.Done()
		cleanup()
	}()

	return ch, cleanup
}

// Publish sends event non-blockingly to every currently subscribed stream.
func (h *RefreshHub[T]) Publish(event T) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.subs {
		select {
		case ch <- event:
		default:
		}
	}
}
