package hip4

import (
	"context"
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
	if err := policy.Validate(); err != nil {
		return fmt.Errorf(
			"invalid stream retry policy: %w",
			err,
		)
	}

	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}

	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		err := c.streamOrderBookOnce(
			ctx,
			encoding,
			onBook,
		)

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err == nil {
			return nil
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
