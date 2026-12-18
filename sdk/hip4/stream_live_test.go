package hip4

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestLiveStreamOrderBook(t *testing.T) {
	if os.Getenv("HIP4_LIVE_STREAM") != "1" {
		t.Skip("live streaming test is disabled")
	}

	client, err := NewStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	encoding, err := EncodeOutcome(
		OutcomeID(11074),
		Side1,
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	stop := errors.New("live experiment complete")

	var received int
	var previousTime uint64

	err = client.streamOrderBookOnce(
		ctx,
		encoding,
		func(book OrderBook) error {
			received++

			t.Logf(
				"snapshot=%d network=%s coin=%s time=%d",
				received,
				book.Network,
				book.Coin,
				book.Time,
			)

			t.Logf(
				"bid_levels=%d ask_levels=%d",
				len(book.Bids()),
				len(book.Asks()),
			)

			if bid, err := book.BestBid(); err == nil {
				t.Logf(
					"best_bid=%s quantity=%s",
					bid.Price,
					bid.Quantity,
				)
			} else {
				t.Logf("best_bid=unavailable")
			}

			if ask, err := book.BestAsk(); err == nil {
				t.Logf(
					"best_ask=%s quantity=%s",
					ask.Price,
					ask.Quantity,
				)
			} else {
				t.Logf("best_ask=unavailable")
			}

			if mid, err := book.Midpoint(); err == nil {
				t.Logf("midpoint=%s", mid)
			}

			if received > 1 && book.Time < previousTime {
				t.Log("observed timestamp regression")
			}

			previousTime = book.Time

			if received >= 3 {
				return stop
			}

			return nil
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf(
			"live stream ended after %d snapshots: %v",
			received,
			err,
		)
	}

	t.Logf(
		"successfully received %d live snapshots",
		received,
	)
}
