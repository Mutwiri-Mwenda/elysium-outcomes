package hip4

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestLiveStreamMultiplex(t *testing.T) {
	if os.Getenv("HIP4_LIVE_STREAM") != "1" {
		t.Skip("live streaming test disabled")
	}

	client, err := NewStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		45*time.Second,
	)
	defer cancel()

	encodings := []OutcomeEncoding{
		110740,
		110741,
	}

	received := make(map[OutcomeEncoding]int)
	stop := errors.New("live verification complete")

	err = client.streamMultiplexOnce(
		ctx,
		encodings,
		func(encoding OutcomeEncoding, book OrderBook) error {
			received[encoding]++

			t.Logf(
				"network=%s coin=%s timestamp=%d bids=%d asks=%d snapshots=%d",
				book.Network,
				book.Coin,
				book.Time,
				len(book.Bids()),
				len(book.Asks()),
				received[encoding],
			)

			for _, bid := range book.Bids() {
				t.Logf(
					"coin=%s bid=%s quantity=%s",
					book.Coin,
					bid.Price,
					bid.Quantity,
				)
			}

			for _, ask := range book.Asks() {
				t.Logf(
					"coin=%s ask=%s quantity=%s",
					book.Coin,
					ask.Price,
					ask.Quantity,
				)
			}

			if received[110740] >= 3 &&
				received[110741] >= 3 {
				return stop
			}

			return nil
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf(
			"live multiplex verification failed: %v; received=%v",
			err,
			received,
		)
	}

	t.Logf(
		"live multiplex verified: side0=%d side1=%d",
		received[110740],
		received[110741],
	)
}
