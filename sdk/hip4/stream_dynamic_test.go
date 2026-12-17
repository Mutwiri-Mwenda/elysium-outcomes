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

func TestStreamDynamicLifecycle(t *testing.T) {
	var connections atomic.Int32
	var operations atomic.Int32

	serverDone := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(serverDone)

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

			expected := []string{
				streamMethodSubscribe,
				streamMethodUnsubscribe,
				streamMethodSubscribe,
			}

			for _, method := range expected {
				_, data, err := conn.Read(ctx)
				if err != nil {
					t.Error(err)
					return
				}

				var request streamRequest

				if err := json.Unmarshal(
					data,
					&request,
				); err != nil {
					t.Error(err)
					return
				}

				if request.Method != method ||
					request.Subscription.Coin != "#110741" ||
					request.Subscription.Type != streamChannelL2Book {
					t.Errorf(
						"unexpected request: %+v",
						request,
					)
					return
				}

				operations.Add(1)

				ack := fmt.Sprintf(
					`{"channel":"subscriptionResponse","data":{"method":%q,"subscription":{"type":"l2Book","coin":"#110741"}}}`,
					method,
				)

				if err := conn.Write(
					ctx,
					websocket.MessageText,
					[]byte(ack),
				); err != nil {
					t.Error(err)
					return
				}

				if method == streamMethodSubscribe {
					snapshot := `{"channel":"l2Book","data":{"coin":"#110741","time":1797513953737,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`

					if err := conn.Write(
						ctx,
						websocket.MessageText,
						[]byte(snapshot),
					); err != nil {
						t.Error(err)
						return
					}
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

	registry, err := newStreamRegistry(client.admission)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	release, err := registry.acquire(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	firstSnapshot := make(chan struct{})
	workerDone := make(chan struct{})

	workerErrors := make(chan error, 1)

	go func() {
		defer close(workerDone)

		select {
		case <-ctx.Done():
			return
		case <-firstSnapshot:
		}

		// Wait until the physical unsubscribe ACK
		// has released the subscription permit.
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()

		for {
			if client.admission.subscriptions.InFlight() == 0 {
				break
			}

			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}

		again, err := registry.acquire(ctx, key)
		if err != nil {
			workerErrors <- err
			cancel()
			return
		}
		defer again()

		<-ctx.Done()
	}()

	stop := errors.New("dynamic lifecycle verified")
	received := 0

	err = client.streamDynamicOnce(
		ctx,
		registry,
		func(encoding OutcomeEncoding, book OrderBook) error {
			received++

			if encoding != 110741 ||
				book.Coin != "#110741" ||
				book.Network != Testnet {
				t.Error("incorrect snapshot routing")
			}

			if client.admission.connections.InFlight() != 1 {
				t.Error("expected one connection permit")
			}

			if client.admission.subscriptions.InFlight() != 1 {
				t.Error("expected one subscription permit")
			}

			if received == 1 {
				release()
				close(firstSnapshot)
				return nil
			}

			return stop
		},
	)

	cancel()
	<-workerDone

	select {
	case workerErr := <-workerErrors:
		t.Fatal(workerErr)
	default:
	}

	if !errors.Is(err, stop) {
		t.Fatalf("unexpected session result: %v", err)
	}

	if received != 2 {
		t.Fatalf("expected two snapshots, got %d", received)
	}

	if connections.Load() != 1 {
		t.Fatal("dynamic lifecycle opened extra connections")
	}

	if operations.Load() != 3 {
		t.Fatal("expected exactly three subscription operations")
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}

	if registry.referenceCount(key) != 0 {
		t.Fatal("consumer reference leaked")
	}

	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server connection did not terminate")
	}
}
