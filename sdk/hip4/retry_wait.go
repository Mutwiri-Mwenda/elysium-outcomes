package hip4

import (
	"context"
	"fmt"
	"time"
)

// newOperationContext creates a bounded context for
// the entire retryable operation.
//
// The caller's earlier deadline always takes precedence
// over the SDK's configured operation timeout.
//
// The returned cancel function must be called when
// the operation finishes.
func newOperationContext(
	parent context.Context,
	budget RetryBudget,
) (context.Context, context.CancelFunc, error) {
	if parent == nil {
		return nil, nil, fmt.Errorf(
			"parent context must not be nil",
		)
	}

	if err := budget.Validate(); err != nil {
		return nil, nil, fmt.Errorf(
			"invalid retry budget: %w",
			err,
		)
	}

	if err := parent.Err(); err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(
		parent,
		budget.OperationTimeout,
	)

	return ctx, cancel, nil
}

// waitForRetry waits for the requested duration
// while respecting context cancellation and deadlines.
//
// A successful return means the waiting period
// has elapsed and cancellation was not observed
// at the final context check.
//
// The caller must still check its context before
// executing another network request.
func waitForRetry(
	ctx context.Context,
	delay time.Duration,
) error {
	if ctx == nil {
		return fmt.Errorf(
			"retry context must not be nil",
		)
	}

	if delay < 0 {
		return fmt.Errorf(
			"retry delay must not be negative",
		)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if delay == 0 {
		return nil
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		// Cancellation and timer completion may
		// become ready at approximately the same time.
		return ctx.Err()
	}
}
