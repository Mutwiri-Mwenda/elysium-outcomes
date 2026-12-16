package hip4

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	// ErrInvalidQueueCapacity identifies an invalid admission-waiter capacity.
	ErrInvalidQueueCapacity = errors.New(
		"invalid admission queue capacity",
	)

	// ErrWaiterRemoved identifies a waiter removed before it acquired admission.
	ErrWaiterRemoved = errors.New(
		"admission waiter removed",
	)
)

// admissionQueue is a bounded FIFO queue of callers
// waiting for coordinated request admission.
//
// It does not acquire weighted tokens or concurrency
// permits.
//
// The queue must not be copied after initialization.
type admissionQueue struct {
	mu       sync.Mutex
	capacity int
	waiters  *list.List
}

// admissionWaiter represents one position in an
// admission queue.
//
// All mutable waiter state is protected by the
// owning queue's mutex.
type admissionWaiter struct {
	owner   *admissionQueue
	element *list.Element

	ready   chan struct{}
	removed chan struct{}

	notified bool
}

// newAdmissionQueue constructs an empty bounded
// FIFO queue.
//
// A capacity of zero disables waiting.
func newAdmissionQueue(
	capacity int,
) (*admissionQueue, error) {
	if capacity < 0 ||
		capacity > MaxAllowedQueuedAttempts {
		return nil, fmt.Errorf(
			"%w: must be between 0 and %d",
			ErrInvalidQueueCapacity,
			MaxAllowedQueuedAttempts,
		)
	}

	return &admissionQueue{
		capacity: capacity,
		waiters:  list.New(),
	}, nil
}

func (q *admissionQueue) validate() error {
	if q == nil || q.waiters == nil {
		return ErrAdmissionUnavailable
	}

	return nil
}

// Capacity returns the configured maximum number
// of waiting callers.
func (q *admissionQueue) Capacity() int {
	if q == nil {
		return 0
	}

	return q.capacity
}

// Len returns a point-in-time queue length.
//
// It is intended for diagnostics, not check-then-act
// admission decisions.
func (q *admissionQueue) Len() int {
	if q == nil || q.waiters == nil {
		return 0
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	return q.waiters.Len()
}

// Enqueue adds a caller to the tail of the queue.
//
// It rejects immediately when the queue is full.
// It does not wait for queue capacity.
func (q *admissionQueue) Enqueue(
	ctx context.Context,
) (*admissionWaiter, error) {
	if ctx == nil {
		return nil, fmt.Errorf(
			"admission queue context must not be nil",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := q.validate(); err != nil {
		return nil, err
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if q.waiters.Len() >= q.capacity {
		return nil, ErrAdmissionQueueFull
	}

	waiter := &admissionWaiter{
		owner:   q,
		ready:   make(chan struct{}),
		removed: make(chan struct{}),
	}

	waiter.element = q.waiters.PushBack(waiter)

	q.notifyHeadLocked()

	return waiter, nil
}

// notifyHeadLocked makes the current head eligible.
//
// The caller must hold q.mu.
func (q *admissionQueue) notifyHeadLocked() {
	front := q.waiters.Front()

	if front == nil {
		return
	}

	waiter := front.Value.(*admissionWaiter)

	if waiter.notified {
		return
	}

	waiter.notified = true

	close(waiter.ready)
}

// IsHead reports whether the supplied waiter
// currently occupies the first queue position.
func (q *admissionQueue) IsHead(
	waiter *admissionWaiter,
) bool {
	if q.validate() != nil ||
		waiter == nil ||
		waiter.owner != q {
		return false
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	return waiter.element != nil &&
		q.waiters.Front() == waiter.element
}

// Remove removes a waiter from its owning queue.
//
// It returns true only when a queue position was
// actually removed.
//
// Repeated and concurrent removals are safe.
func (q *admissionQueue) Remove(
	waiter *admissionWaiter,
) bool {
	if q.validate() != nil ||
		waiter == nil ||
		waiter.owner != q {
		return false
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if waiter.element == nil {
		return false
	}

	q.waiters.Remove(waiter.element)

	waiter.element = nil

	close(waiter.removed)

	q.notifyHeadLocked()

	return true
}

// WaitForHead waits until the caller becomes the
// head of the queue.
//
// Cancellation observed during this method removes
// the caller from the queue.
//
// Successful return does not remove the waiter.
// The caller retains its queue position until
// admission succeeds or the caller abandons it.
func (w *admissionWaiter) WaitForHead(
	ctx context.Context,
) error {
	if ctx == nil {
		return fmt.Errorf(
			"waiter context must not be nil",
		)
	}

	if w == nil || w.owner == nil {
		return ErrAdmissionUnavailable
	}

	if err := ctx.Err(); err != nil {
		w.owner.Remove(w)
		return err
	}

	select {
	case <-ctx.Done():
		w.owner.Remove(w)
		return ctx.Err()

	case <-w.removed:
		if err := ctx.Err(); err != nil {
			return err
		}

		return ErrWaiterRemoved

	case <-w.ready:
		if err := ctx.Err(); err != nil {
			w.owner.Remove(w)
			return err
		}

		if !w.owner.IsHead(w) {
			return ErrWaiterRemoved
		}

		return nil
	}
}
