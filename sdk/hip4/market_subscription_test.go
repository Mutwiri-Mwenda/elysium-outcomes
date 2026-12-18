package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestMarketSubscriptionOwnership(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	first, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	second, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	if stream.registry.referenceCount(key) != 2 {
		t.Fatal("incorrect consumer reference count")
	}

	if len(stream.registry.desired(Testnet)) != 1 {
		t.Fatal("duplicate desired subscription")
	}

	if stream.store.notifier.size() != 2 {
		t.Fatal("incorrect watcher count")
	}

	first.Close()
	first.Close()

	if stream.registry.referenceCount(key) != 1 {
		t.Fatal("first close removed another consumer")
	}

	if stream.store.notifier.size() != 1 {
		t.Fatal("incorrect remaining watcher count")
	}

	if _, open := <-first.Updates(); open {
		t.Fatal("closed subscription channel remains open")
	}

	second.Close()

	if stream.registry.referenceCount(key) != 0 {
		t.Fatal("registry reference leaked")
	}

	if stream.store.notifier.size() != 0 {
		t.Fatal("notification watcher leaked")
	}
}

func TestMarketSubscriptionCancellation(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	subscription, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	cancel()

	select {
	case _, open := <-subscription.Updates():
		if open {
			t.Fatal("expected closed channel")
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not close subscription")
	}

	// Synchronize with cancellation cleanup.
	subscription.Close()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	if stream.registry.referenceCount(key) != 0 {
		t.Fatal("cancellation leaked registry reference")
	}

	if stream.store.notifier.size() != 0 {
		t.Fatal("cancellation leaked watcher")
	}

	if _, exists := subscription.Latest(); exists {
		t.Fatal("closed subscription returned observation")
	}
}

func TestMarketSubscriptionRollback(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	notifier, err := newStreamSnapshotNotifier(1)
	if err != nil {
		t.Fatal(err)
	}

	stream.store.notifier = notifier

	ctx := context.Background()

	first, err := stream.Subscribe(
		ctx, Testnet, 110740,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	_, err = stream.Subscribe(
		ctx, Testnet, 110741,
	)

	if !errors.Is(err, ErrSnapshotWatcherCapacity) {
		t.Fatalf("expected watcher capacity error: %v", err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	if stream.registry.referenceCount(key) != 0 {
		t.Fatal("failed subscription leaked reference")
	}

	if stream.store.notifier.size() != 1 {
		t.Fatal("failed subscription mutated watchers")
	}
}

func TestMarketSubscriptionLatest(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	now := time.UnixMilli(1797514930932)

	stream.store.now = func() time.Time {
		return now
	}

	subscription, err := stream.Subscribe(
		context.Background(),
		Testnet,
		110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	if _, exists := subscription.Latest(); exists {
		t.Fatal("unexpected initial observation")
	}

	generation, err := stream.store.beginSession(
		Testnet,
	)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	book := testStreamSnapshotBook(
		Testnet,
		"#110741",
		uint64(now.UnixMilli()),
	)

	_, err = stream.store.put(
		key, generation, book, subscription.generation,
	)
	if err != nil {
		t.Fatal(err)
	}

	requireSnapshotSignal(
		t, subscription.Updates(),
	)

	observation, exists := subscription.Latest()

	if !exists || !observation.Fresh {
		t.Fatal("fresh observation unavailable")
	}

	if observation.Book.Asks()[0].Price != "0.47" {
		t.Fatal("incorrect observation price")
	}

	stream.store.endSession(Testnet, generation)

	requireSnapshotSignal(
		t, subscription.Updates(),
	)

	observation, exists = subscription.Latest()

	if !exists || observation.Fresh {
		t.Fatal("disconnected observation marked fresh")
	}

	subscription.Close()

	if _, exists := subscription.Latest(); exists {
		t.Fatal("closed subscription exposed observation")
	}
}

func TestMarketSubscriptionConcurrentClose(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	subscription, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	var workers sync.WaitGroup

	for i := 0; i < 32; i++ {
		workers.Add(1)

		go func() {
			defer workers.Done()

			subscription.Latest()
			subscription.Close()
		}()
	}

	cancel()
	workers.Wait()

	if stream.store.notifier.size() != 0 {
		t.Fatal("concurrent close leaked watcher")
	}

	if len(stream.registry.desired(Testnet)) != 0 {
		t.Fatal("concurrent close leaked reference")
	}
}

func TestMarketSubscriptionInvalidInput(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = stream.Subscribe(
		nil, Testnet, 110741,
	)

	if err == nil {
		t.Fatal("nil context accepted")
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	_, err = stream.Subscribe(
		ctx, Testnet, 110741,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}

	_, err = stream.Subscribe(
		context.Background(),
		Network("invalid"),
		110741,
	)

	if err == nil {
		t.Fatal("invalid network accepted")
	}

	stream.mu.Lock()
	stream.closed = true
	stream.mu.Unlock()

	_, err = stream.Subscribe(
		context.Background(),
		Testnet,
		110741,
	)

	if !errors.Is(err, ErrMarketStreamClosed) {
		t.Fatalf("expected closed stream error: %v", err)
	}

	if stream.store.notifier.size() != 0 {
		t.Fatal("invalid input allocated watcher")
	}

	if len(stream.registry.desired(Testnet)) != 0 {
		t.Fatal("invalid input allocated reference")
	}
}
