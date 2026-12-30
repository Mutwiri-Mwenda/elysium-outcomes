package hip4

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func defaultStreamRetryPolicy() RetryPolicy {
	policy := DefaultRetryPolicy()

	policy.MaxAttempts = 6
	policy.InitialBackoff = time.Second
	policy.MaxBackoff = 16 * time.Second
	policy.BackoffMultiplier = 2
	policy.JitterFraction = 0.2

	return policy
}

// streamOrderBook runs sequential streaming sessions
// with bounded reconnection after transient failures.
func (c *StreamClient) streamOrderBook(
	ctx context.Context,
	encoding OutcomeEncoding,
	onBook func(OrderBook) error,
) error {
	return c.streamOrderBookWithRetry(
		ctx,
		encoding,
		defaultStreamRetryPolicy(),
		onBook,
	)
}

func (c *StreamClient) streamOrderBookWithRetry(
	ctx context.Context,
	encoding OutcomeEncoding,
	policy RetryPolicy,
	onBook func(OrderBook) error,
) error {
	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}

	return runStreamWithRetry(
		ctx,
		policy,
		func(ctx context.Context) error {
			return c.streamOrderBookOnce(
				ctx,
				encoding,
				onBook,
			)
		},
	)
}

// runStreamWithRetry runs sequential sessions.
// Each session must release its physical resources
// before returning.
func runStreamWithRetry(
	ctx context.Context,
	policy RetryPolicy,
	session func(context.Context) error,
) error {
	if ctx == nil {
		return fmt.Errorf("context is required")
	}

	if session == nil {
		return fmt.Errorf("stream session is required")
	}

	if err := policy.Validate(); err != nil {
		return fmt.Errorf(
			"invalid stream retry policy: %w",
			err,
		)
	}

	for attempt := 1; ; {
		if err := ctx.Err(); err != nil {
			return err
		}

		err := session(ctx)

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err == nil {
			return nil
		}

		// A deliberate epoch recycle is healthy lifecycle work, not a failed
		// transport attempt. Pace two network workers to the shared 20/min budget
		// without consuming the finite transient-failure retry allowance.
		if errors.Is(err, ErrStreamInterestChanged) {
			if err := waitStreamBackoff(ctx, max(6*time.Second, policy.InitialBackoff)); err != nil {
				return err
			}
			continue
		}
		if !isRetryableStreamFailure(ctx, err) {
			return err
		}

		if attempt >= policy.MaxAttempts {
			return fmt.Errorf(
				"stream retry budget exhausted after %d sessions: %w",
				attempt,
				err,
			)
		}

		delay, backoffErr := backoffDelay(
			policy,
			attempt,
		)
		if backoffErr != nil {
			return fmt.Errorf(
				"calculate stream backoff: %w",
				backoffErr,
			)
		}

		if err := waitStreamBackoff(ctx, delay); err != nil {
			return err
		}
		attempt++
	}
}

func waitStreamBackoff(
	ctx context.Context,
	delay time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return ctx.Err()
	}
}
