package hip4

import (
	"errors"
	"fmt"
	"time"
)

const (
	// DefaultOperationTimeout bounds the default logical read, including admission, requests, waits and retries.
	DefaultOperationTimeout = 15 * time.Second

	// DefaultMinAttemptBudget is the admission/dispatch reserve required for a retry attempt.
	DefaultMinAttemptBudget = 250 * time.Millisecond

	// MaxAllowedOperationTimeout bounds caller-configured logical read timeouts.
	MaxAllowedOperationTimeout = 5 * time.Minute
)

// ErrRetryBudgetExhausted identifies a logical read without enough remaining time for the next attempt.
var ErrRetryBudgetExhausted = errors.New(
	"retry operation budget exhausted",
)

// RetryBudget defines the time constraints for an
// entire retryable operation.
//
// OperationTimeout includes request execution,
// waiting periods and subsequent attempts.
//
// MinAttemptBudget is the time a retry must have left in its operation
// context at admission and HTTP dispatch. The initial attempt uses the
// operation deadline without this reserve.
type RetryBudget struct {
	// OperationTimeout bounds the entire logical read, including admission and waits.
	OperationTimeout time.Duration
	// MinAttemptBudget sets the remaining-time reserve checked at retry admission and dispatch.
	MinAttemptBudget time.Duration
}

// DefaultRetryBudget returns an independent budget
// configuration using the SDK defaults.
func DefaultRetryBudget() RetryBudget {
	return RetryBudget{
		OperationTimeout: DefaultOperationTimeout,
		MinAttemptBudget: DefaultMinAttemptBudget,
	}
}

// Validate checks whether the budget configuration
// satisfies the SDK's supported constraints.
func (b RetryBudget) Validate() error {
	if b.OperationTimeout <= 0 {
		return fmt.Errorf(
			"operation timeout must be positive",
		)
	}

	if b.OperationTimeout > MaxAllowedOperationTimeout {
		return fmt.Errorf(
			"operation timeout must not exceed %s",
			MaxAllowedOperationTimeout,
		)
	}

	if b.MinAttemptBudget <= 0 {
		return fmt.Errorf(
			"minimum attempt budget must be positive",
		)
	}

	if b.MinAttemptBudget > b.OperationTimeout {
		return fmt.Errorf(
			"minimum attempt budget must not exceed operation timeout",
		)
	}

	return nil
}

// remainingRetryBudget returns the time remaining
// until the operation deadline.
//
// Expired deadlines return zero rather than a
// negative duration.
func remainingRetryBudget(
	deadline time.Time,
	now time.Time,
) time.Duration {
	if !deadline.After(now) {
		return 0
	}

	return deadline.Sub(now)
}

// validateRetryBudget determines whether a scheduled
// retry can fit inside the remaining operation budget.
//
// It performs no waiting or network execution.
func validateRetryBudget(
	budget RetryBudget,
	remaining time.Duration,
	delay time.Duration,
) error {
	if err := budget.Validate(); err != nil {
		return fmt.Errorf(
			"invalid retry budget: %w",
			err,
		)
	}

	if delay < 0 {
		return fmt.Errorf(
			"retry delay must not be negative",
		)
	}

	if remaining <= 0 {
		return ErrRetryBudgetExhausted
	}

	// Never permit a caller-provided remaining
	// duration to exceed the configured budget.
	if remaining > budget.OperationTimeout {
		remaining = budget.OperationTimeout
	}

	if delay >= remaining {
		return ErrRetryBudgetExhausted
	}

	// Subtraction is safe because delay is
	// non-negative and strictly below remaining.
	available := remaining - delay

	if available < budget.MinAttemptBudget {
		return ErrRetryBudgetExhausted
	}

	return nil
}
