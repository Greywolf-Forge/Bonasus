package async

import "sync"

type Inbox[T any] struct {
	mu      sync.Mutex
	ready   chan struct{}
	pending []T
}

func NewInbox[T any]() *Inbox[T]           { return &Inbox[T]{ready: make(chan struct{}, 1)} }
func (q *Inbox[T]) Ready() <-chan struct{} { return q.ready }
func (q *Inbox[T]) Post(v T)               { q.PostBatch([]T{v}) }

func (q *Inbox[T]) PostBatch(v []T) {
	if len(v) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending = append(q.pending, v...)
	select {
	case q.ready <- struct{}{}:
	default:
	}
}
func (q *Inbox[T]) Take() []T {
	q.mu.Lock()
	defer q.mu.Unlock()
	select {
	case <-q.ready:
	default:
	}
	rows := q.pending
	q.pending = nil
	return rows
}
