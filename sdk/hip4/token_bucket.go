package hip4

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/time/rate"
)

var (
	// ErrAdmissionDeadline identifies an admission wait that exceeded the available deadline.
	ErrAdmissionDeadline = errors.New(
		"rate limit admission exceeds context deadline",
	)

	// ErrAdmissionUnavailable identifies an uninitialized or unusable local admission controller.
	ErrAdmissionUnavailable = errors.New(
		"rate limit admission unavailable",
	)
)

// tokenBucket provides concurrency-safe weighted
// admission within a single process.
//
// It must not be copied after initialization.
// Consumers should share the same pointer.
type tokenBucket struct {
	config  RateLimitConfig
	limiter *rate.Limiter
}

// newTokenBucket constructs a fully initialized
// token bucket using a validated configuration.
func newTokenBucket(
	config RateLimitConfig,
) (*tokenBucket, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	return &tokenBucket{
		config: config,
		limiter: rate.NewLimiter(
			rate.Limit(config.RefillRate()),
			config.BurstWeight,
		),
	}, nil
}

// Config returns an independent copy of the
// token bucket configuration.
func (b *tokenBucket) Config() RateLimitConfig {
	return b.config
}

// validate checks the bucket and request weight.
func (b *tokenBucket) validate(weight int) error {
	if b == nil || b.limiter == nil {
		return ErrAdmissionUnavailable
	}

	return b.config.ValidateWeight(weight)
}

// TryAcquire attempts immediate weighted admission.
//
// A false result means insufficient capacity.
// It does not create a future reservation.
func (b *tokenBucket) TryAcquire(
	weight int,
) (bool, error) {
	if err := b.validate(weight); err != nil {
		return false, err
	}

	return b.limiter.AllowN(
		time.Now(),
		weight,
	), nil
}

// Acquire waits for weighted capacity while
// respecting the caller's context.
//
// A successful acquisition consumes capacity.
// Capacity is not automatically refunded after
// a successful acquisition.
func (b *tokenBucket) Acquire(
	ctx context.Context,
	weight int,
) error {
	if ctx == nil {
		return fmt.Errorf(
			"admission context must not be nil",
		)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := b.validate(weight); err != nil {
		return err
	}

	err := b.limiter.WaitN(ctx, weight)

	if err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			return contextErr
		}

		if _, hasDeadline := ctx.Deadline(); hasDeadline {
			return fmt.Errorf(
				"%w: %w",
				ErrAdmissionDeadline,
				err,
			)
		}

		return fmt.Errorf(
			"%w: %w",
			ErrAdmissionUnavailable,
			err,
		)
	}

	// Cancellation may race with the library's
	// successful timer completion. Do not authorize
	// dispatch if cancellation is already observable.
	if err := ctx.Err(); err != nil {
		return err
	}

	return nil
}
