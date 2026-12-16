package hip4

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ErrCooldownBlocked identifies a shared scope blocked by an unrepresentable upstream Retry-After; it must not silently resume early.
var ErrCooldownBlocked = errors.New(
	"shared cooldown blocked by unrepresentable retry-after",
)

// cooldownSnapshot represents a consistent observation
// of the shared cooldown state.
//
// Changed is closed whenever the cooldown is extended
// or transitions into the blocked state.
type cooldownSnapshot struct {
	Until   time.Time
	Blocked bool
	Changed <-chan struct{}
}

// Remaining returns the remaining finite cooldown.
//
// Blocked must be checked independently because an
// indefinite block has no finite remaining duration.
func (s cooldownSnapshot) Remaining(
	now time.Time,
) time.Duration {
	if !s.Until.After(now) {
		return 0
	}

	return s.Until.Sub(now)
}

// sharedCooldown coordinates upstream throttling
// across consumers sharing the same instance.
//
// It must not be copied after initialization.
type sharedCooldown struct {
	mu sync.Mutex

	config RateLimitConfig

	until   time.Time
	blocked bool
	changed chan struct{}
}

func newSharedCooldown(
	config RateLimitConfig,
) (*sharedCooldown, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &sharedCooldown{
		config:  config,
		changed: make(chan struct{}),
	}, nil
}

func (c *sharedCooldown) validate() error {
	if c == nil {
		return ErrAdmissionUnavailable
	}

	return nil
}

// notifyLocked broadcasts a state change.
//
// The caller must hold c.mu.
func (c *sharedCooldown) notifyLocked() {
	close(c.changed)

	c.changed = make(chan struct{})
}

// Snapshot returns the current cooldown state and
// its associated change notification atomically.
func (c *sharedCooldown) Snapshot() (
	cooldownSnapshot,
	error,
) {
	if err := c.validate(); err != nil {
		return cooldownSnapshot{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.changed == nil {
		return cooldownSnapshot{},
			ErrAdmissionUnavailable
	}

	return cooldownSnapshot{
		Until:   c.until,
		Blocked: c.blocked,
		Changed: c.changed,
	}, nil
}

// Observe processes an operation failure.
//
// Only HTTP 429 responses modify shared cooldown
// state. Wrapped HTTP errors are supported.
//
// An unrepresentable Retry-After transitions the
// instance into a fail-closed state.
func (c *sharedCooldown) Observe(
	failure error,
) error {
	if err := c.validate(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.changed == nil {
		return ErrAdmissionUnavailable
	}

	var httpErr *HTTPError

	if !errors.As(failure, &httpErr) ||
		httpErr == nil ||
		httpErr.StatusCode != http.StatusTooManyRequests {
		return nil
	}

	if c.blocked {
		return ErrCooldownBlocked
	}

	now := time.Now()

	delay, malformed, err := retryAfterDelay(failure, httpErr, now)
	if errors.Is(err, ErrRetryAfterTooLong) {
		c.blocked = true
		c.notifyLocked()

		return ErrCooldownBlocked
	}

	floor := c.config.MinSharedCooldown
	if malformed {
		floor = c.config.MaxSharedCooldown
	}
	delay = max(delay, floor)

	// Do not cap a valid server-provided duration
	// using the local fallback maximum.
	until := now.Add(delay)

	if until.After(c.until) {
		c.until = until

		c.notifyLocked()
	}

	return nil
}

// Wait blocks until the currently observed cooldown
// expires, changes, or the caller's context ends.
//
// A successful return is not an admission permit.
// The unified controller must recheck cooldown state
// as part of its final admission decision.
func (c *sharedCooldown) Wait(
	ctx context.Context,
) error {
	if ctx == nil {
		return fmt.Errorf(
			"cooldown context must not be nil",
		)
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		snapshot, err := c.Snapshot()

		if err != nil {
			return err
		}

		if snapshot.Blocked {
			return ErrCooldownBlocked
		}

		delay := snapshot.Remaining(time.Now())

		if delay == 0 {
			return ctx.Err()
		}

		timer := time.NewTimer(delay)

		select {
		case <-ctx.Done():
			timer.Stop()

			return ctx.Err()

		case <-snapshot.Changed:
			timer.Stop()

			// Reevaluate the new cooldown state.

		case <-timer.C:
			timer.Stop()

			// Reevaluate rather than assuming that
			// the cooldown has necessarily expired.
		}
	}
}
