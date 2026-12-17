package hip4

import (
	"context"
	"fmt"
)

func (c *StreamClient) streamDynamic(
	ctx context.Context,
	registry *streamRegistry,
	onBook func(OutcomeEncoding, OrderBook) error,
) error {
	return c.streamDynamicWithRetry(
		ctx,
		registry,
		defaultStreamRetryPolicy(),
		onBook,
	)
}

func (c *StreamClient) streamDynamicWithRetry(
	ctx context.Context,
	registry *streamRegistry,
	policy RetryPolicy,
	onBook func(OutcomeEncoding, OrderBook) error,
) error {
	if registry == nil {
		return fmt.Errorf("registry is required")
	}

	if onBook == nil {
		return fmt.Errorf("order book handler is required")
	}

	return runStreamWithRetry(
		ctx,
		policy,
		func(ctx context.Context) error {
			return c.streamDynamicOnce(
				ctx,
				registry,
				onBook,
			)
		},
	)
}
