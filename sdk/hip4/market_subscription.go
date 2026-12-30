package hip4

import (
	"context"
	"fmt"
	"sync"
)

// MarketSubscription represents consumer interest in
// one outcome side on a specific network.
//
// A subscription must not be copied.
type MarketSubscription struct {
	mu sync.Mutex

	stream     *MarketStream
	key        streamSubscriptionKey
	generation uint64

	updates <-chan struct{}

	releaseReference func()
	releaseWatcher   func()
	stopCancellation func() bool

	closed bool
}

// Subscribe registers consumer interest in a market.
//
// Registration does not guarantee that an upstream
// connection or fresh observation is available.
func (s *MarketStream) Subscribe(
	ctx context.Context,
	network Network,
	encoding OutcomeEncoding,
) (*MarketSubscription, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context is required")
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	key := streamSubscriptionKey{
		Network:  network,
		Encoding: encoding,
	}

	s.mu.Lock()

	if s.closed {
		s.mu.Unlock()
		return nil, ErrMarketStreamClosed
	}

	if err := ctx.Err(); err != nil {
		s.mu.Unlock()
		return nil, err
	}

	releaseReference, err := s.registry.acquire(
		ctx, key,
	)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}

	updates, releaseWatcher, err := s.store.watch(
		ctx, key,
	)
	if err != nil {
		releaseReference()
		s.mu.Unlock()
		return nil, err
	}

	subscription := &MarketSubscription{
		stream:           s,
		key:              key,
		generation:       s.registry.interestGeneration(key),
		updates:          updates,
		releaseReference: releaseReference,
		releaseWatcher:   releaseWatcher,
	}

	// Register ownership before exposing the subscription
	// or allowing cancellation cleanup.
	s.subscriptions[subscription] = struct{}{}

	subscription.mu.Lock()

	subscription.stopCancellation = context.AfterFunc(
		ctx,
		subscription.Close,
	)

	subscription.mu.Unlock()

	// Never call subscription.Close while holding
	// the stream mutex.
	s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		subscription.Close()
		return nil, err
	}

	return subscription, nil
}

// Updates returns coalesced state-change notifications.
//
// Consumers should call Latest immediately after
// subscribing and after each notification.
func (s *MarketSubscription) Updates() <-chan struct{} {
	return s.updates
}

// Latest returns the latest available observation.
//
// Freshness is evaluated at retrieval time.
func (s *MarketSubscription) Latest() (
	MarketObservation, bool,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return MarketObservation{}, false
	}

	return s.stream.registry.latest(s.key, s.generation)
}

// Close releases consumer-owned resources.
//
// Close is safe to call repeatedly and concurrently.
func (s *MarketSubscription) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}

	s.closed = true

	if s.stopCancellation != nil {
		s.stopCancellation()
	}

	s.releaseWatcher()
	s.releaseReference()

	// Remove this subscription from stream ownership.
	s.stream.mu.Lock()
	delete(s.stream.subscriptions, s)
	s.stream.mu.Unlock()
}
