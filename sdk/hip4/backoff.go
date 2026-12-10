package hip4

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// backoffDelay calculates the delay before the specified
// retry using a concurrency-safe random source.
//
// Retry numbering starts at 1.
func backoffDelay(
	policy RetryPolicy,
	retryNumber int,
) (time.Duration, error) {
	return calculateBackoff(
		policy,
		retryNumber,
		rand.Float64(),
	)
}

// calculateBackoff calculates exponential backoff with
// symmetric proportional jitter.
//
// randomSample must be between 0 and 1, inclusive.
// Accepting the sample explicitly allows deterministic
// testing without relying on random seeds or real sleeps.
func calculateBackoff(
	policy RetryPolicy,
	retryNumber int,
	randomSample float64,
) (time.Duration, error) {
	if err := policy.Validate(); err != nil {
		return 0, fmt.Errorf(
			"invalid retry policy: %w",
			err,
		)
	}

	if retryNumber < 1 {
		return 0, fmt.Errorf(
			"retry number must be at least 1",
		)
	}

	if retryNumber >= policy.MaxAttempts {
		return 0, fmt.Errorf(
			"retry number %d exceeds retry budget of %d",
			retryNumber,
			policy.MaxAttempts-1,
		)
	}

	if math.IsNaN(randomSample) ||
		math.IsInf(randomSample, 0) ||
		randomSample < 0 ||
		randomSample > 1 {
		return 0, fmt.Errorf(
			"random sample must be finite and between 0 and 1",
		)
	}

	maximum := float64(policy.MaxBackoff)

	base := float64(policy.InitialBackoff)

	for i := 1; i < retryNumber; i++ {
		// Clamp before multiplication to prevent
		// unbounded arithmetic growth.
		if base >= maximum/policy.BackoffMultiplier {
			base = maximum
			break
		}

		base *= policy.BackoffMultiplier
	}

	jitterMultiplier := 1 +
		policy.JitterFraction*(2*randomSample-1)

	delay := base * jitterMultiplier

	// Positive jitter must never exceed MaxBackoff.
	if delay > maximum {
		delay = maximum
	}

	// Preserve a positive delay even when maximum
	// jitter produces zero or a sub-nanosecond value.
	if delay < 1 {
		delay = 1
	}

	return time.Duration(delay), nil
}
