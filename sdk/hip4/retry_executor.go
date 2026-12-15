package hip4

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// executeWithRetry executes a read-only operation
// under a bounded retry policy and operation budget.
//
// The operation must respect its supplied context.
// This function must not be used for non-idempotent
// financial writes.
func executeWithRetry[T any](
	parent context.Context,
	policy RetryPolicy,
	budget RetryBudget,
	operation func(context.Context) (T, error),
) (T, error) {
	var zero T

	if operation == nil {
		return zero, fmt.Errorf(
			"retry operation must not be nil",
		)
	}

	if err := policy.Validate(); err != nil {
		return zero, fmt.Errorf(
			"invalid retry policy: %w",
			err,
		)
	}

	ctx, cancel, err := newOperationContext(
		parent,
		budget,
	)
	if err != nil {
		return zero, err
	}
	defer cancel()

	deadline, _ := ctx.Deadline()

	var lastError error

	for attempt := 1; attempt <= policy.MaxAttempts; attempt++ {
		// Cancellation takes precedence before dispatch.
		if err := ctx.Err(); err != nil {
			if lastError == nil {
				return zero, err
			}

			return zero, &RetryError{
				Attempts:  attempt - 1,
				LastError: lastError,
				Reason:    err,
			}
		}

		// Recheck the attempt reserve after waiting.
		// Timer completion does not guarantee that
		// enough execution time remains.
		if attempt > 1 {
			remaining := remainingRetryBudget(
				deadline,
				time.Now(),
			)

			if err := validateRetryBudget(
				budget,
				remaining,
				0,
			); err != nil {
				return zero, &RetryError{
					Attempts:  attempt - 1,
					LastError: lastError,
					Reason:    err,
				}
			}
		}

		result, operationErr := operation(ctx)

		// Do not report success after observed cancellation.
		if contextErr := ctx.Err(); contextErr != nil {
			if operationErr != nil {
				lastError = operationErr
			}

			return zero, &RetryError{
				Attempts:  attempt,
				LastError: lastError,
				Reason:    contextErr,
			}
		}

		if operationErr == nil {
			return result, nil
		}

		if attempt > 1 && errors.Is(operationErr, ErrRetryBudgetExhausted) {
			// Admission stopped this retry before HTTP dispatch. Preserve the
			// preceding attempt failure and the actual number of attempts.
			return zero, &RetryError{
				Attempts:  attempt - 1,
				LastError: lastError,
				Reason:    operationErr,
			}
		}

		lastError = operationErr

		// Permanent failures must not be retried.
		if !isRetryable(operationErr) {
			if attempt == 1 {
				return zero, operationErr
			}

			return zero, &RetryError{
				Attempts:  attempt,
				LastError: lastError,
				Reason:    ErrNotRetryable,
			}
		}

		// MaxAttempts includes the initial request.
		if attempt == policy.MaxAttempts {
			return zero, &RetryError{
				Attempts:  attempt,
				LastError: lastError,
				Reason:    ErrRetryAttemptsExhausted,
			}
		}

		// The first failed attempt schedules retry number 1.
		delay, err := scheduleRetry(
			policy,
			attempt,
			operationErr,
			time.Now(),
		)
		if err != nil {
			return zero, &RetryError{
				Attempts:  attempt,
				LastError: lastError,
				Reason:    err,
			}
		}

		remaining := remainingRetryBudget(
			deadline,
			time.Now(),
		)

		if err := validateRetryBudget(
			budget,
			remaining,
			delay,
		); err != nil {
			return zero, &RetryError{
				Attempts:  attempt,
				LastError: lastError,
				Reason:    err,
			}
		}

		if err := waitForRetry(ctx, delay); err != nil {
			return zero, &RetryError{
				Attempts:  attempt,
				LastError: lastError,
				Reason:    err,
			}
		}
	}

	// Defensive fallback. A validated policy and the
	// attempt exhaustion check make this unreachable
	// during normal execution.
	return zero, &RetryError{
		Attempts:  policy.MaxAttempts,
		LastError: lastError,
		Reason:    ErrRetryAttemptsExhausted,
	}
}
