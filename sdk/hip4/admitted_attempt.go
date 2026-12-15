package hip4

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type cooldownObservationError struct {
	cause error
}

func (e *cooldownObservationError) Error() string {
	return "observe HTTP attempt failure"
}

func (e *cooldownObservationError) Unwrap() error {
	return e.cause
}

// executeAdmittedAttempt executes one prepared HTTP
// attempt under the client's shared admission scope.
//
// Successful admission permanently consumes the
// assigned request weight.
//
// The concurrency permit is released on every return
// path, including cancellation and HTTP failure.
func executeAdmittedAttempt[T any](
	ctx context.Context,
	client *Client,
	request *preparedReadRequest,
	allowNull bool,
	reserve time.Duration,
) (*T, error) {
	if ctx == nil {
		return nil, fmt.Errorf(
			"attempt context must not be nil",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if client == nil || client.transport == nil {
		return nil, fmt.Errorf(
			"HIP-4 client is not initialized",
		)
	}

	if err := client.rateLimiter.validate(); err != nil {
		return nil, err
	}

	if request == nil {
		return nil, invalidReadRequest(
			ErrInvalidReadRequest,
		)
	}

	controller := client.rateLimiter.controller

	admissionCtx := ctx
	var cutoff time.Time
	var cancelAdmission context.CancelFunc
	deadline, hasDeadline := ctx.Deadline()
	if reserve > 0 && hasDeadline {
		cutoff = deadline.Add(-reserve)
		// The exact boundary is eligible. The derived context only bounds
		// admission waiting. HTTP still receives the operation context.
		admissionCtx, cancelAdmission = context.WithDeadlineCause(ctx, cutoff.Add(time.Nanosecond), ErrRetryBudgetExhausted)
		defer cancelAdmission()
	}

	release, err := controller.acquire(admissionCtx, request.weight, cutoff)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		} else if admissionCtx.Err() == context.DeadlineExceeded &&
			context.Cause(admissionCtx) == ErrRetryBudgetExhausted {
			err = ErrRetryBudgetExhausted
		}
		return nil, fmt.Errorf("acquire HTTP attempt admission: %w", err)
	}

	defer release()
	if cancelAdmission != nil {
		cancelAdmission()
	}

	// Cancellation may occur immediately after
	// successful admission.
	//
	// Release the concurrency permit, but do not
	// refund the consumed request weight.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	now := time.Now()
	if hasDeadline && !now.Before(deadline) {
		return nil, context.DeadlineExceeded
	}
	if !cutoff.IsZero() && now.After(cutoff) {
		return nil, ErrRetryBudgetExhausted
	}

	result, err := executeInfo[T](
		ctx,
		client,
		request.operation,
		request.payload,
		allowNull,
	)

	if err != nil {
		// Observe upstream failures before releasing
		// the concurrency permit.
		//
		// This ensures that a newly observed cooldown
		// is visible to subsequent admissions.
		if observationErr := controller.Observe(
			err,
		); observationErr != nil {
			return nil, errors.Join(
				err,
				&cooldownObservationError{cause: observationErr},
			)
		}

		return nil, err
	}

	return result, nil
}
