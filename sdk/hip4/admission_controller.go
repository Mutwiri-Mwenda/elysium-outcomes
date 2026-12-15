package hip4

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"
)

// admissionController coordinates weighted rate limits,
// concurrency limits, FIFO waiting and upstream cooldown.
//
// Its components are exclusively owned by the controller.
//
// Lock ordering:
//
//	controller.mu -> component mutex
//
// Component methods must never acquire controller.mu.
//
// The controller must not be copied after initialization.
type admissionController struct {
	mu sync.Mutex

	config RateLimitConfig

	bucket      *tokenBucket
	concurrency *concurrencyLimiter
	queue       *admissionQueue
	cooldown    *sharedCooldown

	changed chan struct{}
}

// admissionSnapshot is a diagnostic observation of
// controller state.
//
// It must not be used for check-then-act admission.
type admissionSnapshot struct {
	InFlight      int
	Queued        int
	Tokens        float64
	CooldownUntil time.Time
	Blocked       bool
}

func newAdmissionController(
	config RateLimitConfig,
) (*admissionController, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	bucket, err := newTokenBucket(config)
	if err != nil {
		return nil, err
	}

	concurrency, err := newConcurrencyLimiter(
		config.MaxConcurrentAttempts,
	)
	if err != nil {
		return nil, err
	}

	queue, err := newAdmissionQueue(
		config.MaxQueuedAttempts,
	)
	if err != nil {
		return nil, err
	}

	cooldown, err := newSharedCooldown(config)
	if err != nil {
		return nil, err
	}

	return &admissionController{
		config:      config,
		bucket:      bucket,
		concurrency: concurrency,
		queue:       queue,
		cooldown:    cooldown,
		changed:     make(chan struct{}),
	}, nil
}

func (c *admissionController) validate() error {
	if c == nil ||
		c.bucket == nil ||
		c.concurrency == nil ||
		c.queue == nil ||
		c.cooldown == nil {
		return ErrAdmissionUnavailable
	}

	return nil
}

// notifyLocked broadcasts a resource state change.
//
// The caller must hold c.mu.
func (c *admissionController) notifyLocked() {
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *admissionController) Config() RateLimitConfig {
	return c.config
}

func (c *admissionController) Snapshot() (
	admissionSnapshot,
	error,
) {
	if err := c.validate(); err != nil {
		return admissionSnapshot{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	cooldown, err := c.cooldown.Snapshot()
	if err != nil {
		return admissionSnapshot{}, err
	}

	return admissionSnapshot{
		InFlight:      c.concurrency.InFlight(),
		Queued:        c.queue.Len(),
		Tokens:        c.bucket.limiter.TokensAt(time.Now()),
		CooldownUntil: cooldown.Until,
		Blocked:       cooldown.Blocked,
	}, nil
}

// Observe serializes upstream cooldown observations
// with final admission decisions.
//
// This method must eventually be called for every
// HTTP attempt, including the final retry attempt.
func (c *admissionController) Observe(
	failure error,
) error {
	if err := c.validate(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.cooldown.Observe(failure)
}

// tokenDelayLocked calculates the approximate time
// until sufficient tokens become available.
//
// It does not reserve or consume tokens.
//
// The caller must hold c.mu.
func (c *admissionController) tokenDelayLocked(
	now time.Time,
	weight int,
) time.Duration {
	available := c.bucket.limiter.TokensAt(now)

	deficit := float64(weight) - available

	if deficit <= 0 {
		return 0
	}

	nanoseconds := math.Ceil(
		deficit /
			c.config.RefillRate() *
			float64(time.Second),
	)

	if nanoseconds < 1 {
		return time.Nanosecond
	}

	return time.Duration(nanoseconds)
}

// newRelease wraps a concurrency permit so that
// releasing it also notifies waiting callers.
func (c *admissionController) newRelease(
	release func(),
) func() {
	var once sync.Once

	return func() {
		once.Do(func() {
			c.mu.Lock()
			defer c.mu.Unlock()

			release()
			c.notifyLocked()
		})
	}
}

// removeWaiter removes an abandoned queue position.
//
// It serializes removal with other controller
// operations.
func (c *admissionController) removeWaiter(
	waiter *admissionWaiter,
) {
	if waiter == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.queue.Remove(waiter) {
		c.notifyLocked()
	}
}

// Acquire waits until all admission conditions are
// satisfied or the caller can no longer wait.
//
// A successful admission consumes weight exactly once
// and returns an idempotent concurrency release.
//
// Consumed tokens are not refunded.
func (c *admissionController) Acquire(
	ctx context.Context,
	weight int,
) (func(), error) {
	return c.acquire(ctx, weight, time.Time{})
}

// cutoff is the latest inclusive time at which a retry can consume tokens.
// The caller bounds waiting with a context ending immediately after cutoff.
func (c *admissionController) acquire(ctx context.Context, weight int, cutoff time.Time) (func(), error) {
	if ctx == nil {
		return nil, fmt.Errorf(
			"admission context must not be nil",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := c.validate(); err != nil {
		return nil, err
	}

	if err := c.config.ValidateWeight(weight); err != nil {
		return nil, err
	}

	var waiter *admissionWaiter

	defer func() {
		c.removeWaiter(waiter)
	}()

	for {
		c.mu.Lock()

		if err := ctx.Err(); err != nil {
			c.mu.Unlock()
			return nil, err
		}

		cooldown, err := c.cooldown.Snapshot()
		if err != nil {
			c.mu.Unlock()
			return nil, err
		}

		if cooldown.Blocked {
			c.mu.Unlock()
			return nil, ErrCooldownBlocked
		}

		if !cutoff.IsZero() {
			// Refill and cooldown elapse together. Ignore queue position and
			// permit release timing because neither gives a safe lower bound.
			if time.Now().After(cutoff) || cooldown.Until.After(cutoff) ||
				c.bucket.limiter.TokensAt(cutoff) < float64(weight) {
				c.mu.Unlock()
				return nil, ErrRetryBudgetExhausted
			}
		}

		eligible := false

		if waiter == nil {
			eligible = c.queue.Len() == 0
		} else {
			eligible = c.queue.IsHead(waiter)
		}

		var delay time.Duration

		if eligible {
			now := time.Now()

			delay = cooldown.Remaining(now)

			if delay == 0 &&
				c.concurrency.InFlight() <
					c.concurrency.Capacity() {

				delay = c.tokenDelayLocked(now, weight)

				if delay == 0 {
					release, acquired, err :=
						c.concurrency.TryAcquire()

					if err != nil {
						c.mu.Unlock()
						return nil, err
					}

					if acquired {
						if err := ctx.Err(); err != nil {
							release()
							c.mu.Unlock()
							return nil, err
						}

						// Use a fresh timestamp while
						// holding the controller mutex.
						now = time.Now()

						if !cutoff.IsZero() && now.After(cutoff) {
							release()
							c.mu.Unlock()
							return nil, ErrRetryBudgetExhausted
						}

						if c.bucket.limiter.AllowN(
							now,
							weight,
						) {
							if waiter != nil {
								c.queue.Remove(waiter)
								waiter = nil
							}

							c.notifyLocked()

							permit := c.newRelease(
								release,
							)

							c.mu.Unlock()

							return permit, nil
						}

						release()

						delay = c.tokenDelayLocked(
							time.Now(),
							weight,
						)

						if delay == 0 {
							delay = time.Nanosecond
						}
					}
				}
			}
		}

		if waiter == nil {
			waiter, err = c.queue.Enqueue(ctx)

			if err != nil {
				c.mu.Unlock()
				return nil, err
			}
		}

		isHead := c.queue.IsHead(waiter)

		changed := c.changed

		c.mu.Unlock()

		if !isHead {
			// Do not reserve tokens or permits while
			// waiting behind another caller.
			select {
			case <-ctx.Done():
				return nil, ctx.Err()

			case <-waiter.ready:
				continue

			case <-cooldown.Changed:
				continue
			}
		}

		if err := waitForAdmissionChange(
			ctx,
			delay,
			changed,
			cooldown.Changed,
		); err != nil {
			return nil, err
		}
	}
}

// waitForAdmissionChange waits for a relevant resource
// notification or an estimated time-based transition.
//
// A zero delay means that no timer is necessary.
//
// No controller mutex may be held during this call.
func waitForAdmissionChange(
	ctx context.Context,
	delay time.Duration,
	changed <-chan struct{},
	cooldownChanged <-chan struct{},
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	var timer *time.Timer
	var timerChannel <-chan time.Time

	if delay > 0 {
		timer = time.NewTimer(delay)
		timerChannel = timer.C

		defer timer.Stop()
	}

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-changed:
		return nil

	case <-cooldownChanged:
		return nil

	case <-timerChannel:
		return nil
	}
}
