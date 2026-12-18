package hip4

import "context"

// watch registers a consumer for snapshot state changes.
//
// Consumers must retrieve the latest snapshot after
// registration and after each subsequent notification.
//
// The returned release function must be called when
// the consumer no longer requires updates.
func (s *streamSnapshotStore) watch(
	ctx context.Context,
	key streamSubscriptionKey,
) (<-chan struct{}, func(), error) {
	return s.notifier.subscribe(ctx, key)
}
