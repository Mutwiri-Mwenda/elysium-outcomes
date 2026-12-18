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

func TestStreamDynamicRestoration(t *testing.T) {
	var connections atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			attempt := connections.Add(1)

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

			var expected Coin

			switch attempt {
			case 1:
				expected = "#110741"
			case 2:
				expected = "#110740"
			default:
				t.Error("unexpected extra connection")
				return
			}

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

			if request.Method != streamMethodSubscribe ||
				request.Subscription.Type != streamChannelL2Book ||
				request.Subscription.Coin != expected {
				t.Errorf(
					"attempt %d: unexpected subscription %+v",
					attempt,
					request,
				)
				return
			}

			ack := fmt.Sprintf(
				`{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":%q}}}`,
				expected,
			)

			if err := conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(ack),
			); err != nil {
				t.Error(err)
				return
			}

			snapshot := fmt.Sprintf(
				`{"channel":"l2Book","data":{"coin":%q,"time":1797514930932,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
				expected,
			)

			if err := conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(snapshot),
			); err != nil {
				t.Error(err)
				return
			}

			if attempt == 1 {
				// Force an abrupt transport failure.
				return
			}

			_, _, _ = conn.Read(ctx)
		}),
	)
	defer server.Close()

	client, err := newTestStreamClient(
		StreamConfig{Network: Testnet},
	)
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
		10*time.Second,
	)
	defer cancel()

	oldKey := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	newKey := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110740,
	}

	releaseOld, err := registry.acquire(ctx, oldKey)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseOld()

	var releaseNew func()

	defer func() {
		if releaseNew != nil {
			releaseNew()
		}
	}()

	policy := defaultStreamRetryPolicy()
	policy.MaxAttempts = 2
	policy.InitialBackoff = 100 * time.Millisecond
	policy.MaxBackoff = 100 * time.Millisecond
	policy.JitterFraction = 0

	stop := errors.New("restoration verified")
	received := 0

	err = client.streamDynamicWithRetry(
		ctx,
		registry,
		policy,
		func(
			encoding OutcomeEncoding,
			book OrderBook,
		) error {
			received++

			if client.admission.connections.InFlight() != 1 {
				return errors.New("overlapping connections")
			}

			if client.admission.subscriptions.InFlight() != 1 {
				return errors.New("incorrect physical permit count")
			}

			switch received {
			case 1:
				if encoding != oldKey.Encoding {
					return errors.New("unexpected initial subscription")
				}

				releaseOld()

				var acquireErr error

				releaseNew, acquireErr = registry.acquire(
					ctx,
					newKey,
				)

				if acquireErr != nil {
					return acquireErr
				}

				t.Log("Consumer interest changed")
				return nil

			case 2:
				if encoding != newKey.Encoding {
					return errors.New("restored obsolete subscription")
				}

				t.Log("Latest desired subscription restored")
				return stop

			default:
				return errors.New("unexpected extra snapshot")
			}
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf("restoration failed: %v", err)
	}

	if connections.Load() != 2 {
		t.Fatalf(
			"expected two sequential connections, got %d",
			connections.Load(),
		)
	}

	if received != 2 {
		t.Fatal("unexpected snapshot count")
	}

	if registry.referenceCount(oldKey) != 0 ||
		registry.referenceCount(newKey) != 1 {
		t.Fatal("incorrect restored desired state")
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}
}
