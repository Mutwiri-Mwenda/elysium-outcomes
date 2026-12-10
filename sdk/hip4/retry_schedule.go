package hip4

import (
	"errors"
	"fmt"
	"time"
)

var ErrNotRetryable = errors.New(
	"operation failure is not retryable",
)

// scheduleRetry determines the waiting period before
// the next retry.
//
// It does not sleep or execute another request.
func scheduleRetry(
	policy RetryPolicy,
	retryNumber int,
	failure error,
	now time.Time,
) (time.Duration, error) {
	return calculateRetrySchedule(
		policy,
		retryNumber,
		failure,
		now,
		backoffDelay,
	)
}

// calculateRetrySchedule accepts a backoff calculator
// so scheduling decisions can be tested deterministically.
func calculateRetrySchedule(
	policy RetryPolicy,
	retryNumber int,
	failure error,
	now time.Time,
	calculateDelay func(
		RetryPolicy,
		int,
	) (time.Duration, error),
) (time.Duration, error) {
	if !isRetryable(failure) {
		return 0, ErrNotRetryable
	}

	if err := policy.Validate(); err != nil {
		return 0, fmt.Errorf(
			"invalid retry policy: %w",
			err,
		)
	}

	if retryNumber < 1 ||
		retryNumber >= policy.MaxAttempts {
		return 0, fmt.Errorf(
			"retry number %d is outside permitted attempts",
			retryNumber,
		)
	}

	if calculateDelay == nil {
		return 0, fmt.Errorf(
			"backoff calculator must not be nil",
		)
	}

	localDelay, err := calculateDelay(
		policy,
		retryNumber,
	)
	if err != nil {
		return 0, fmt.Errorf(
			"calculate local backoff: %w",
			err,
		)
	}

	if localDelay <= 0 ||
		localDelay > policy.MaxBackoff {
		return 0, fmt.Errorf(
			"local backoff outside permitted bounds",
		)
	}

	var httpErr *HTTPError

	if !errors.As(failure, &httpErr) {
		return localDelay, nil
	}

	serverDelay, present, err := parseRetryAfter(
		httpErr.RetryAfter,
		now,
	)

	if errors.Is(err, ErrInvalidRetryAfter) {
		// Malformed server hints do not override
		// the validated local retry policy.
		return localDelay, nil
	}

	if err != nil {
		return 0, err
	}

	if !present {
		return localDelay, nil
	}

	if serverDelay > policy.MaxBackoff {
		// Never shorten a valid server-directed delay
		// to fit the local waiting limit.
		return 0, ErrRetryAfterTooLong
	}

	if serverDelay > localDelay {
		return serverDelay, nil
	}

	return localDelay, nil
}
