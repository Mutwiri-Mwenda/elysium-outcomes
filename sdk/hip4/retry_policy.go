package hip4

import (
	"fmt"
	"math"
	"time"
)

const (
	// DefaultMaxAttempts counts the initial HTTP attempt plus permitted retry attempts.
	DefaultMaxAttempts = 3
	// DefaultInitialBackoff is the first retry backoff before jitter.
	DefaultInitialBackoff = 200 * time.Millisecond
	// DefaultMaxBackoff caps exponential retry backoff before applicable shared cooldown.
	DefaultMaxBackoff = 5 * time.Second
	// DefaultBackoffMultiplier is the default exponential backoff factor.
	DefaultBackoffMultiplier = 2.0
	// DefaultJitterFraction is the default relative jitter bound.
	DefaultJitterFraction = 0.2

	// MaxAllowedAttempts bounds a configured retry attempt count.
	MaxAllowedAttempts = 10
	// MaxAllowedBackoff bounds a configured retry backoff cap.
	MaxAllowedBackoff = time.Minute
)

// RetryPolicy configures bounded read retries. It must never be reused as a financial-write policy.
type RetryPolicy struct {
	// MaxAttempts counts the initial attempt and all retries.
	MaxAttempts int
	// InitialBackoff sets the first positive retry delay.
	InitialBackoff time.Duration
	// MaxBackoff caps the exponential backoff component.
	MaxBackoff time.Duration
	// BackoffMultiplier sets a finite exponential factor in the validated range.
	BackoffMultiplier float64
	// JitterFraction sets a finite relative randomization bound between zero and one.
	JitterFraction float64
}

// DefaultRetryPolicy returns an independent copy of the default read-retry policy.
func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxAttempts:       DefaultMaxAttempts,
		InitialBackoff:    DefaultInitialBackoff,
		MaxBackoff:        DefaultMaxBackoff,
		BackoffMultiplier: DefaultBackoffMultiplier,
		JitterFraction:    DefaultJitterFraction,
	}
}

// Validate rejects unbounded, nonfinite or internally inconsistent read-retry settings.
func (p RetryPolicy) Validate() error {
	if p.MaxAttempts < 1 ||
		p.MaxAttempts > MaxAllowedAttempts {
		return fmt.Errorf(
			"maximum attempts must be between 1 and %d",
			MaxAllowedAttempts,
		)
	}

	if p.InitialBackoff <= 0 {
		return fmt.Errorf(
			"initial backoff must be positive",
		)
	}

	if p.MaxBackoff <= 0 {
		return fmt.Errorf(
			"maximum backoff must be positive",
		)
	}

	if p.InitialBackoff > p.MaxBackoff {
		return fmt.Errorf(
			"initial backoff must not exceed maximum backoff",
		)
	}

	if p.MaxBackoff > MaxAllowedBackoff {
		return fmt.Errorf(
			"maximum backoff must not exceed %s",
			MaxAllowedBackoff,
		)
	}

	if math.IsNaN(p.BackoffMultiplier) ||
		math.IsInf(p.BackoffMultiplier, 0) ||
		p.BackoffMultiplier < 1 ||
		p.BackoffMultiplier > 10 {
		return fmt.Errorf(
			"backoff multiplier must be finite and between 1 and 10",
		)
	}

	if math.IsNaN(p.JitterFraction) ||
		math.IsInf(p.JitterFraction, 0) ||
		p.JitterFraction < 0 ||
		p.JitterFraction > 1 {
		return fmt.Errorf(
			"jitter fraction must be finite and between 0 and 1",
		)
	}

	return nil
}
