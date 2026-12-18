package hip4

import (
	"context"
	"errors"
	"fmt"
)

func (c *StreamClient) streamSnapshots(
	ctx context.Context,
	registry *streamRegistry,
	store *streamSnapshotStore,
) error {
	return c.streamSnapshotsWithRetry(
		ctx,
		registry,
		store,
		defaultStreamRetryPolicy(),
	)
}

func (c *StreamClient) streamSnapshotsWithRetry(
	ctx context.Context,
	registry *streamRegistry,
	store *streamSnapshotStore,
	policy RetryPolicy,
) error {
	if registry == nil {
		return fmt.Errorf("registry is required")
	}

	if store == nil {
		return fmt.Errorf("snapshot store is required")
	}

	return runStreamWithRetry(
		ctx,
		policy,
		func(ctx context.Context) error {
			return c.streamSnapshotSession(
				ctx,
				registry,
				store,
			)
		},
	)
}

func (c *StreamClient) streamSnapshotSession(
	ctx context.Context,
	registry *streamRegistry,
	store *streamSnapshotStore,
) error {
	if ctx == nil {
		return fmt.Errorf("context is required")
	}

	if registry == nil || store == nil {
		return fmt.Errorf(
			"registry and snapshot store are required",
		)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	generation, err := store.beginSession(c.network)
	if err != nil {
		return err
	}

	defer store.endSession(c.network, generation)

	return c.streamDynamicOnce(
		ctx,
		registry,
		func(
			encoding OutcomeEncoding,
			book OrderBook,
		) error {
			key := streamSubscriptionKey{
				Network:  c.network,
				Encoding: encoding,
			}

			if registry.referenceCount(key) == 0 {
				return nil
			}

			_, err := store.put(
				key,
				generation,
				book,
			)

			if errors.Is(err, ErrSnapshotOutOfOrder) ||
				errors.Is(err, ErrSnapshotExpired) {
				return nil
			}

			return err
		},
	)
}
