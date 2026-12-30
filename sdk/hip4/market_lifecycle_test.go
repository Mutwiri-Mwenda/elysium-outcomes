package hip4

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestMarketLifecycleCloseBeforeRun(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	subscription, err := stream.Subscribe(
		context.Background(),
		Testnet,
		110741,
	)
	if err != nil {
		t.Fatal(err)
	}

	stream.Close()
	stream.Close()

	requireMarketSubscriptionClosed(
		t, subscription, "shutdown left subscription open",
	)

	if stream.store.notifier.size() != 0 {
		t.Fatal("shutdown leaked watcher")
	}

	if len(stream.registry.desired(Testnet)) != 0 {
		t.Fatal("shutdown leaked reference")
	}

	err = stream.Run(context.Background())

	if !errors.Is(err, ErrMarketStreamClosed) {
		t.Fatalf("closed stream accepted Run: %v", err)
	}
}

func TestMarketLifecycleRunAndClose(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	subscription, err := stream.Subscribe(
		context.Background(),
		Testnet,
		110741,
	)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan Network, 2)
	stopped := make(chan Network, 2)
	done := make(chan error, 1)

	worker := func(
		ctx context.Context,
		network Network,
	) error {
		started <- network
		<-ctx.Done()
		stopped <- network
		return ctx.Err()
	}

	go func() {
		done <- stream.run(ctx, worker)
	}()

	networks := make(map[Network]bool)

	for i := 0; i < 2; i++ {
		select {
		case network := <-started:
			networks[network] = true

		case <-ctx.Done():
			t.Fatal("worker startup timed out")
		}
	}

	if !networks[Mainnet] || !networks[Testnet] {
		t.Fatal("incorrect worker ownership")
	}

	err = stream.run(ctx, worker)

	if !errors.Is(err, ErrMarketStreamAlreadyRunning) {
		t.Fatalf("duplicate Run accepted: %v", err)
	}

	stream.Close()

	if len(stopped) != 2 {
		t.Fatal("Close returned before workers stopped")
	}

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected Run result: %v", err)
		}

	case <-ctx.Done():
		t.Fatal("Run did not terminate")
	}

	requireMarketSubscriptionClosed(
		t, subscription, "shutdown left subscription open",
	)

	if stream.store.notifier.size() != 0 {
		t.Fatal("shutdown leaked watcher")
	}

	if len(stream.registry.desired(Testnet)) != 0 {
		t.Fatal("shutdown leaked reference")
	}
}

func TestMarketLifecycleParentCancellation(t *testing.T) {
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
		context.Background(),
		Mainnet,
		110741,
	)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{}, 2)
	done := make(chan error, 1)

	go func() {
		done <- stream.run(
			ctx,
			func(
				ctx context.Context,
				network Network,
			) error {
				started <- struct{}{}
				<-ctx.Done()
				return ctx.Err()
			},
		)
	}()

	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("worker did not start")
		}
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected cancellation: %v", err)
		}

	case <-time.After(time.Second):
		t.Fatal("Run did not terminate")
	}

	requireMarketSubscriptionClosed(
		t, subscription, "parent cancellation leaked subscription",
	)

	if stream.store.notifier.size() != 0 {
		t.Fatal("parent cancellation leaked watcher")
	}

	stream.Close()
}

func TestMarketLifecycleConcurrentClose(t *testing.T) {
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

	var subscriptions []*MarketSubscription

	for i := 0; i < 32; i++ {
		subscription, err := stream.Subscribe(
			ctx,
			Testnet,
			110741,
		)
		if err != nil {
			t.Fatal(err)
		}

		subscriptions = append(
			subscriptions,
			subscription,
		)
	}

	var workers sync.WaitGroup

	for _, subscription := range subscriptions {
		workers.Add(1)

		go func(s *MarketSubscription) {
			defer workers.Done()
			s.Close()
		}(subscription)
	}

	for i := 0; i < 16; i++ {
		workers.Add(1)

		go func() {
			defer workers.Done()
			stream.Close()
		}()
	}

	cancel()
	workers.Wait()

	if stream.store.notifier.size() != 0 {
		t.Fatal("concurrent shutdown leaked watchers")
	}

	if len(stream.registry.desired(Testnet)) != 0 {
		t.Fatal("concurrent shutdown leaked references")
	}

	stream.mu.Lock()
	defer stream.mu.Unlock()

	if len(stream.subscriptions) != 0 {
		t.Fatal("subscription ownership leaked")
	}
}

func TestMarketLifecycleFailureIsolation(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	expected := errors.New("testnet protocol failure")

	mainnetStarted := make(chan struct{})
	testnetFailed := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		done <- stream.run(
			ctx,
			func(
				ctx context.Context,
				network Network,
			) error {
				if network == Testnet {
					close(testnetFailed)
					return expected
				}

				close(mainnetStarted)
				<-ctx.Done()
				return ctx.Err()
			},
		)
	}()

	select {
	case <-mainnetStarted:
	case <-ctx.Done():
		t.Fatal("mainnet worker did not start")
	}

	select {
	case <-testnetFailed:
	case <-ctx.Done():
		t.Fatal("testnet worker did not terminate")
	}

	select {
	case err := <-done:
		t.Fatalf("testnet failure stopped stream: %v", err)
	default:
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, expected) {
			t.Fatalf("worker failure lost: %v", err)
		}

	case <-time.After(time.Second):
		t.Fatal("stream did not terminate")
	}
}

func requireMarketSubscriptionClosed(
	t *testing.T,
	subscription *MarketSubscription,
	message string,
) {
	t.Helper()

	timer := time.NewTimer(time.Second)
	defer timer.Stop()

	for {
		select {
		case _, open := <-subscription.Updates():
			if !open {
				return
			}
		case <-timer.C:
			t.Fatal(message)
		}
	}
}
