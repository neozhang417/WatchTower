package log

import "sync/atomic"

// Multiple producers reserve slots in order. Only the sender advances head.
// A reserved but unpublished slot is never skipped, even across wraparound.
type eventQueue struct {
	slots      []atomic.Pointer[Event]
	head, tail atomic.Uint64
	waiting    atomic.Bool
	wake       chan struct{}
}

func newQueue(n int) *eventQueue {
	return &eventQueue{slots: make([]atomic.Pointer[Event], n), wake: make(chan struct{}, 1)}
}
func (q *eventQueue) push(e *Event) bool {
	n := uint64(len(q.slots))
	for {
		head := q.head.Load()
		tail := q.tail.Load()
		if tail-head >= n {
			return false
		}
		if q.tail.CompareAndSwap(tail, tail+1) {
			q.slots[tail%n].Store(e)
			if q.waiting.Load() && q.waiting.Swap(false) {
				select {
				case q.wake <- struct{}{}:
				default:
				}
			}
			return true
		}
	}
}
func (q *eventQueue) pop() *Event {
	head := q.head.Load()
	slot := &q.slots[head%uint64(len(q.slots))]
	if e := slot.Load(); e != nil {
		slot.Store(nil)
		q.head.Store(head + 1)
		return e
	}
	return nil
}
func (q *eventQueue) next() *Event {
	if e := q.pop(); e != nil {
		return e
	}
	// Recheck after arming the wakeup to cover a concurrent publication.
	q.waiting.Store(true)
	return q.pop()
}
