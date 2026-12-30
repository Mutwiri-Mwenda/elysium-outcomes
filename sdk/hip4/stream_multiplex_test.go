package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestStreamMultiplexMultipleMarkets(t *testing.T) {
	var connections atomic.Int32
	var requests atomic.Int32

	stop := errors.New("all snapshots received")

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			connections.Add(1)

			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.CloseNow()

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer cancel()

			coins := make([]Coin, 0, 2)

			for i := 0; i < 2; i++ {
				_, data, err := conn.Read(ctx)
				if err != nil {
					t.Error(err)
					return
				}

				var request streamRequest

				if err := json.Unmarshal(data, &request); err != nil {
					t.Error(err)
					return
				}

				if request.Method != streamMethodSubscribe ||
					request.Subscription.Type != streamChannelL2Book {
					t.Error("invalid subscription request")
					return
				}

				requests.Add(1)
				coins = append(coins, request.Subscription.Coin)

				ack := fmt.Sprintf(
					`{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":%q,"nSigFigs":null,"mantissa":null,"fast":false}}}`,
					request.Subscription.Coin,
				)

				if err := conn.Write(
					ctx,
					websocket.MessageText,
					[]byte(ack),
				); err != nil {
					t.Error(err)
					return
				}
			}

			for _, coin := range coins {
				snapshot := fmt.Sprintf(
					`{"channel":"l2Book","data":{"coin":%q,"time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
					coin,
				)

				if err := conn.Write(
					ctx,
					websocket.MessageText,
					[]byte(snapshot),
				); err != nil {
					t.Error(err)
					return
				}
			}

			_, _, _ = conn.Read(ctx)
		}),
	)
	defer server.Close()

	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	client.endpoint = "ws" +
		strings.TrimPrefix(server.URL, "http")

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	received := make(map[OutcomeEncoding]OrderBook)

	err = client.streamMultiplexOnce(
		ctx,
		[]OutcomeEncoding{
			110740,
			110741,
			110741,
		},
		func(encoding OutcomeEncoding, book OrderBook) error {
			received[encoding] = book

			if client.admission.connections.InFlight() != 1 {
				t.Error("expected one connection permit")
			}

			if client.admission.subscriptions.InFlight() != 2 {
				t.Error("expected two subscription permits")
			}

			if len(received) == 2 {
				return stop
			}

			return nil
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf("unexpected session result: %v", err)
	}

	if connections.Load() != 1 {
		t.Fatal("expected one physical connection")
	}

	if requests.Load() != 2 {
		t.Fatal("expected two unique subscriptions")
	}

	for _, encoding := range []OutcomeEncoding{110740, 110741} {
		book, exists := received[encoding]
		if !exists {
			t.Fatalf("missing snapshot for %d", encoding)
		}

		coin, err := encoding.Coin()
		if err != nil {
			t.Fatal(err)
		}

		if book.Coin != coin || book.Network != Testnet {
			t.Fatal("incorrect snapshot routing")
		}
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permits leaked")
	}
}
