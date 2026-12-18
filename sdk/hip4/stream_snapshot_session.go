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

	registry.mu.Lock()
	if registry.store == nil {
		registry.store = store
	}
	if registry.store != store {
		registry.mu.Unlock()
		return fmt.Errorf("registry already owns another snapshot store")
	}
	registry.mu.Unlock()
	generation, err := store.beginSession(c.network)
	if err != nil {
		return err
	}

	defer store.endSession(c.network, generation)

	return c.streamDynamicOnceInterested(
		ctx,
		registry,
		func(
			encoding OutcomeEncoding,
			interest uint64,
			book OrderBook,
		) error {
			key := streamSubscriptionKey{
				Network:  c.network,
				Encoding: encoding,
			}

			_, err := registry.publish(key, interest, generation, book)
			if errors.Is(err, ErrStreamInterestChanged) || errors.Is(err, ErrSnapshotCapacity) {
				return nil
			}

			if errors.Is(err, ErrSnapshotOutOfOrder) ||
				errors.Is(err, ErrSnapshotExpired) {
				return nil
			}

			return err
		},
		func() { store.markConnected(c.network, generation) },
	)
}
