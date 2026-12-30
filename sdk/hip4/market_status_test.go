package hip4

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMarketStatusInitial(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	for _, network := range []Network{
		Mainnet, Testnet,
	} {
		status, err := stream.Status(network)
		if err != nil {
			t.Fatal(err)
		}

		if status.State != MarketWorkerIdle {
			t.Fatal("incorrect initial state")
		}

		if status.Network != network {
			t.Fatal("incorrect network identity")
		}

		if status.Err != nil {
			t.Fatal("unexpected initial error")
		}
	}
}

func TestMarketStatusTransitions(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	expected := errors.New("protocol failure")

	tests := []struct {
		state MarketWorkerState
		err   error
	}{
		{MarketWorkerWaiting, nil},
		{MarketWorkerRunning, nil},
		{MarketWorkerFailed, expected},
	}

	for _, tc := range tests {
		stream.setWorkerStatus(
			Testnet, tc.state, tc.err,
		)

		status, err := stream.Status(Testnet)
		if err != nil {
			t.Fatal(err)
		}

		if status.State != tc.state {
			t.Fatalf("incorrect state: %s", status.State)
		}

		if !errors.Is(status.Err, tc.err) {
			t.Fatal("incorrect worker error")
		}

		if status.ChangedAt.IsZero() {
			t.Fatal("missing transition timestamp")
		}
	}

	mainnet, err := stream.Status(Mainnet)
	if err != nil {
		t.Fatal(err)
	}

	if mainnet.State != MarketWorkerIdle {
		t.Fatal("testnet changed mainnet status")
	}
}

func TestMarketStatusNotifications(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	ctx := context.Background()

	mainnet, err := stream.Subscribe(
		ctx, Mainnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer mainnet.Close()

	testnet, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer testnet.Close()

	stream.setWorkerStatus(
		Testnet,
		MarketWorkerFailed,
		errors.New("testnet unavailable"),
	)

	requireSnapshotSignal(t, testnet.Updates())
	requireNoSnapshotSignal(t, mainnet.Updates())
}

func TestMarketStatusImmediateFailure(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	expected := errors.New("terminal testnet failure")

	done := make(chan error, 1)
	mainnetStarted := make(chan struct{})

	go func() {
		done <- stream.run(
			ctx,
			func(
				ctx context.Context,
				network Network,
			) error {
				if network == Testnet {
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

	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()

	timer := time.NewTimer(time.Second)
	defer timer.Stop()

waitForFailure:
	for {
		status, err := stream.Status(Testnet)
		if err != nil {
			t.Fatal(err)
		}

		if status.State == MarketWorkerFailed {
			if !errors.Is(status.Err, expected) {
				t.Fatal("terminal error lost")
			}
			break waitForFailure
		}

		select {
		case <-ticker.C:
		case <-timer.C:
			t.Fatal("failure status was not published")
		}
	}

	select {
	case err := <-done:
		t.Fatalf("testnet failure stopped mainnet: %v", err)
	default:
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, expected) {
			t.Fatalf("Run lost terminal error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("stream did not terminate")
	}

	status, err := stream.Status(Mainnet)
	if err != nil {
		t.Fatal(err)
	}

	if status.State != MarketWorkerStopped {
		t.Fatal("mainnet shutdown not reported")
	}

	status, err = stream.Status(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	if status.State != MarketWorkerFailed {
		t.Fatal("shutdown erased terminal failure")
	}
}

func TestMarketStatusInvalidNetwork(t *testing.T) {
	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	_, err = stream.Status(Network("invalid"))

	if err == nil {
		t.Fatal("invalid network accepted")
	}
}
