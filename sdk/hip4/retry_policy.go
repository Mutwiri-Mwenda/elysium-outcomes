package hip4

import (
	"fmt"
	"math"
	"time"
)

const (
	DefaultMaxAttempts       = 3
	DefaultInitialBackoff    = 200 * time.Millisecond
	DefaultMaxBackoff        = 5 * time.Second
	DefaultBackoffMultiplier = 2.0
	DefaultJitterFraction    = 0.2

	MaxAllowedAttempts = 10
	MaxAllowedBackoff  = time.Minute
)

type RetryPolicy struct {
	MaxAttempts       int
	InitialBackoff    time.Duration
	MaxBackoff        time.Duration
	BackoffMultiplier float64
	JitterFraction    float64
}

func DefaultRetryPolicy() RetryPolicy {
	return RetryPolicy{
		MaxAttempts:       DefaultMaxAttempts,
		InitialBackoff:    DefaultInitialBackoff,
		MaxBackoff:        DefaultMaxBackoff,
		BackoffMultiplier: DefaultBackoffMultiplier,
		JitterFraction:    DefaultJitterFraction,
	}
}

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
