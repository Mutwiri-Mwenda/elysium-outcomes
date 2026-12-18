package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func requireSnapshotSignal(
	t *testing.T,
	channel <-chan struct{},
) {
	t.Helper()

	select {
	case _, open := <-channel:
		if !open {
			t.Fatal("notification channel closed")
		}
	default:
		t.Fatal("expected notification")
	}
}

func requireNoSnapshotSignal(
	t *testing.T,
	channel <-chan struct{},
) {
	t.Helper()

	select {
	case <-channel:
		t.Fatal("unexpected notification")
	default:
	}
}

func TestStreamSnapshotNotifierRouting(t *testing.T) {
	notifier, err := newStreamSnapshotNotifier(10)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	first := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	second := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110740,
	}

	third := streamSubscriptionKey{
		Network:  Mainnet,
		Encoding: 110741,
	}

	a, releaseA, err := notifier.subscribe(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseA()

	b, releaseB, err := notifier.subscribe(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseB()

	c, releaseC, err := notifier.subscribe(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseC()

	d, releaseD, err := notifier.subscribe(ctx, third)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseD()

	notifier.publish(first)

	requireSnapshotSignal(t, a)
	requireSnapshotSignal(t, b)

	requireNoSnapshotSignal(t, c)
	requireNoSnapshotSignal(t, d)

	notifier.publishNetwork(Testnet)

	requireSnapshotSignal(t, a)
	requireSnapshotSignal(t, b)
	requireSnapshotSignal(t, c)

	requireNoSnapshotSignal(t, d)
}

func TestStreamSnapshotNotifierCoalescing(t *testing.T) {
	notifier, err := newStreamSnapshotNotifier(10)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	channel, release, err := notifier.subscribe(
		context.Background(), key,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	for i := 0; i < 10000; i++ {
		notifier.publish(key)
	}

	if len(channel) != 1 {
		t.Fatal("notifications were not coalesced")
	}

	requireSnapshotSignal(t, channel)
	requireNoSnapshotSignal(t, channel)

	notifier.publish(key)

	requireSnapshotSignal(t, channel)
}

func TestStreamSnapshotNotifierCapacity(t *testing.T) {
	notifier, err := newStreamSnapshotNotifier(1)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	channel, release, err := notifier.subscribe(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, _, err = notifier.subscribe(ctx, key)

	if !errors.Is(err, ErrSnapshotWatcherCapacity) {
		t.Fatalf("expected capacity rejection: %v", err)
	}

	release()
	release()

	if notifier.size() != 0 {
		t.Fatal("watcher capacity leaked")
	}

	if _, open := <-channel; open {
		t.Fatal("released channel remains open")
	}

	_, nextRelease, err := notifier.subscribe(ctx, key)
	if err != nil {
		t.Fatal(err)
	}

	nextRelease()

	if notifier.size() != 0 {
		t.Fatal("replacement watcher leaked")
	}
}

func TestStreamSnapshotNotifierConcurrentAccess(t *testing.T) {
	notifier, err := newStreamSnapshotNotifier(100)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	ctx := context.Background()

	var workers sync.WaitGroup

	for i := 0; i < 16; i++ {
		workers.Add(1)

		go func() {
			defer workers.Done()

			for j := 0; j < 100; j++ {
				channel, release, err :=
					notifier.subscribe(ctx, key)

				if err != nil {
					t.Error(err)
					return
				}

				notifier.publish(key)

				select {
				case <-channel:
				default:
				}

				release()
				release()
			}
		}()
	}

	workers.Add(1)

	go func() {
		defer workers.Done()

		for i := 0; i < 1000; i++ {
			notifier.publish(key)
			notifier.publishNetwork(Testnet)
		}
	}()

	workers.Wait()

	if notifier.size() != 0 {
		t.Fatal("concurrent watcher cleanup failed")
	}

	if len(notifier.watchers) != 0 {
		t.Fatal("empty watcher groups retained")
	}
}

func TestStreamSnapshotNotifierInvalidInput(t *testing.T) {
	notifier, err := newStreamSnapshotNotifier(10)
	if err != nil {
		t.Fatal(err)
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	_, _, err = notifier.subscribe(nil, key)

	if err == nil {
		t.Fatal("nil context accepted")
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	_, _, err = notifier.subscribe(ctx, key)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}

	key.Network = Network("invalid")

	_, _, err = notifier.subscribe(
		context.Background(), key,
	)

	if err == nil {
		t.Fatal("invalid network accepted")
	}

	if notifier.size() != 0 {
		t.Fatal("invalid subscription allocated watcher")
	}
}
