package hip4

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var (
	// ErrInvalidConcurrencyLimit identifies an invalid concurrent-attempt limit.
	ErrInvalidConcurrencyLimit = errors.New(
		"invalid concurrency limit",
	)
)

// concurrencyLimiter bounds the number of
// simultaneously held concurrency permits.
//
// Consumers must share the same limiter pointer
// to enforce a common concurrency limit.
type concurrencyLimiter struct {
	slots chan struct{}
}

// newConcurrencyLimiter constructs a limiter
// with a fixed maximum number of active permits.
func newConcurrencyLimiter(
	limit int,
) (*concurrencyLimiter, error) {
	if limit <= 0 ||
		limit > MaxAllowedConcurrentAttempts {
		return nil, fmt.Errorf(
			"%w: must be between 1 and %d",
			ErrInvalidConcurrencyLimit,
			MaxAllowedConcurrentAttempts,
		)
	}

	return &concurrencyLimiter{
		slots: make(chan struct{}, limit),
	}, nil
}

// Capacity returns the maximum number of permits.
func (l *concurrencyLimiter) Capacity() int {
	if l == nil {
		return 0
	}

	return cap(l.slots)
}

// InFlight returns a point-in-time count of held
// permits.
//
// This is diagnostic information, not an admission
// decision. The value may change immediately.
func (l *concurrencyLimiter) InFlight() int {
	if l == nil {
		return 0
	}

	return len(l.slots)
}

func (l *concurrencyLimiter) validate() error {
	if l == nil || l.slots == nil {
		return ErrAdmissionUnavailable
	}

	return nil
}

// newRelease creates an idempotent release function
// for an already acquired permit.
//
// Concurrent calls release the permit exactly once.
func (l *concurrencyLimiter) newRelease() func() {
	var once sync.Once

	return func() {
		once.Do(func() {
			<-l.slots
		})
	}
}

// TryAcquire attempts to acquire a permit without
// waiting for capacity.
//
// When capacity is unavailable, it returns
// nil, false, nil.
func (l *concurrencyLimiter) TryAcquire() (
	func(),
	bool,
	error,
) {
	if err := l.validate(); err != nil {
		return nil, false, err
	}

	select {
	case l.slots <- struct{}{}:
		return l.newRelease(), true, nil

	default:
		return nil, false, nil
	}
}

// Acquire waits for a concurrency permit while
// respecting context cancellation.
//
// A successful caller owns one permit and must
// invoke the returned release function.
func (l *concurrencyLimiter) Acquire(
	ctx context.Context,
) (func(), error) {
	if ctx == nil {
		return nil, fmt.Errorf(
			"concurrency context must not be nil",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := l.validate(); err != nil {
		return nil, err
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()

	case l.slots <- struct{}{}:
		release := l.newRelease()

		// Both select cases may become ready
		// concurrently. If cancellation is already
		// observable, return the acquired capacity.
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}

		return release, nil
	}
}
