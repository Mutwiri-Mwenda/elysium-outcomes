package hip4

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestMarketWorkerLazyStartup(t *testing.T) {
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

	started := make(chan struct{}, 1)
	done := make(chan error, 1)

	go func() {
		done <- runMarketWorker(
			ctx,
			Testnet,
			stream.registry,
			func(ctx context.Context) error {
				started <- struct{}{}
				<-ctx.Done()
				return ctx.Err()
			},
		)
	}()

	// No consumer interest: no session.
	select {
	case <-started:
		t.Fatal("worker started without interest")

	case <-time.After(
		2 * marketWorkerInterestInterval,
	):
	}

	// Mainnet interest must not start Testnet.
	mainnet, err := stream.Subscribe(
		ctx, Mainnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer mainnet.Close()

	select {
	case <-started:
		t.Fatal("worker crossed network boundaries")

	case <-time.After(
		2 * marketWorkerInterestInterval,
	):
	}

	testnet, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer testnet.Close()

	select {
	case <-started:
		t.Log("worker started after network interest")

	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected worker result: %v", err)
		}

	case <-time.After(time.Second):
		t.Fatal("worker did not terminate")
	}
}

func TestMarketWorkerTerminalFailure(t *testing.T) {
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
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	expected := errors.New("terminal protocol failure")

	var attempts atomic.Int32

	err = runMarketWorker(
		ctx,
		Testnet,
		stream.registry,
		func(context.Context) error {
			attempts.Add(1)
			return expected
		},
	)

	if !errors.Is(err, expected) {
		t.Fatalf("terminal failure lost: %v", err)
	}

	if attempts.Load() != 1 {
		t.Fatal("terminal failure triggered restart")
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	if stream.registry.referenceCount(key) != 1 {
		t.Fatal("worker failure removed consumer interest")
	}
}

func TestMarketWorkerIdleCancellation(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	var attempts atomic.Int32

	done := make(chan error, 1)

	go func() {
		done <- runMarketWorker(
			ctx,
			Testnet,
			stream.registry,
			func(context.Context) error {
				attempts.Add(1)
				return nil
			},
		)
	}()

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected worker result: %v", err)
		}

	case <-time.After(time.Second):
		t.Fatal("idle worker did not terminate")
	}

	if attempts.Load() != 0 {
		t.Fatal("cancelled idle worker started session")
	}
}

func TestMarketWorkerInvalidInput(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	runner := func(context.Context) error {
		return nil
	}

	tests := []struct {
		name     string
		ctx      context.Context
		network  Network
		registry *streamRegistry
		runner   func(context.Context) error
	}{
		{
			name:     "nil context",
			network:  Testnet,
			registry: stream.registry,
			runner:   runner,
		},
		{
			name:     "invalid network",
			ctx:      ctx,
			network:  Network("invalid"),
			registry: stream.registry,
			runner:   runner,
		},
		{
			name:    "nil registry",
			ctx:     ctx,
			network: Testnet,
			runner:  runner,
		},
		{
			name:     "nil runner",
			ctx:      ctx,
			network:  Testnet,
			registry: stream.registry,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := runMarketWorker(
				tc.ctx,
				tc.network,
				tc.registry,
				tc.runner,
			)

			if err == nil {
				t.Fatal("invalid worker input accepted")
			}
		})
	}
}
