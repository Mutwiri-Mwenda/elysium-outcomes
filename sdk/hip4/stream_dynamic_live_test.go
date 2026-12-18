package hip4

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestStreamDynamicLive(t *testing.T) {
	if os.Getenv("HIP4_LIVE_STREAM") != "1" {
		t.Skip("live streaming verification disabled")
	}

	client, err := NewStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(client.admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		90*time.Second,
	)
	defer cancel()

	yes := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110740,
	}

	no := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	releaseYes, err := registry.acquire(ctx, yes)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseYes()

	var releaseNo func()

	defer func() {
		if releaseNo != nil {
			releaseNo()
		}
	}()

	stop := errors.New("live dynamic lifecycle verified")

	phase := 0

	err = runStreamWithRetry(ctx, defaultStreamRetryPolicy(), func(ctx context.Context) error {
		return client.streamDynamicOnce(
			ctx,
			registry,
			func(encoding OutcomeEncoding, book OrderBook) error {
				t.Logf(
					"phase=%d coin=%s time=%d bids=%d asks=%d connections=%d subscriptions=%d",
					phase,
					book.Coin,
					book.Time,
					len(book.Levels[0]),
					len(book.Levels[1]),
					client.admission.connections.InFlight(),
					client.admission.subscriptions.InFlight(),
				)

				if client.admission.connections.InFlight() != 1 {
					return errors.New("unexpected connection count")
				}

				switch phase {
				case 0:
					if encoding != yes.Encoding {
						return errors.New("unexpected initial market")
					}

					releaseNo, err = registry.acquire(ctx, no)
					if err != nil {
						return err
					}

					phase = 1
					t.Log("Added NO subscription")

				case 1:
					if encoding == no.Encoding {
						releaseNo()
						phase = 2
						t.Log("Removed NO subscription")
					}

				case 2:
					if encoding == yes.Encoding &&
						client.admission.subscriptions.InFlight() == 1 {

						releaseNo, err = registry.acquire(ctx, no)
						if err != nil {
							return err
						}

						phase = 3
						t.Log("Restored NO subscription")
					}

				case 3:
					if encoding == no.Encoding {
						phase = 4
						return stop
					}
				}

				return nil
			},
		)
	})

	if !errors.Is(err, stop) {
		t.Fatalf("live session failed at phase %d: %v", phase, err)
	}

	if phase != 4 {
		t.Fatalf("incomplete lifecycle: phase=%d", phase)
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}

	t.Log("Live dynamic subscription lifecycle verified")
}
