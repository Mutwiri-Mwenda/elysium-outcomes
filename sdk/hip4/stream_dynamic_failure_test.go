package hip4

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestStreamDynamicFailures(t *testing.T) {
	tests := []struct {
		name      string
		message   string
		abrupt    bool
		retryable bool
	}{
		{
			name:      "abrupt disconnect",
			abrupt:    true,
			retryable: true,
		},
		{
			name:    "malformed envelope",
			message: `{"channel":`,
		},
		{
			name:    "unexpected acknowledgement",
			message: `{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110751"}}}`,
		},
		{
			name:    "snapshot before acknowledgement",
			message: `{"channel":"l2Book","data":{"coin":"#110741","time":1797514930932,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
		},
		{
			name:    "upstream rejection",
			message: `{"channel":"error","data":"subscription rejected"}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			serverDone := make(chan struct{})

			server := httptest.NewServer(
				http.HandlerFunc(func(
					w http.ResponseWriter,
					r *http.Request,
				) {
					defer close(serverDone)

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

					// Wait for the subscription request.
					_, _, err = conn.Read(ctx)
					if err != nil {
						t.Error(err)
						return
					}

					if tc.abrupt {
						return
					}

					err = conn.Write(
						ctx,
						websocket.MessageText,
						[]byte(tc.message),
					)
					if err != nil {
						t.Error(err)
						return
					}

					// Wait for the client to close.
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

			registry, err := newStreamRegistry(
				client.admission,
			)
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

			callbacks := 0

			err = client.streamDynamicOnce(
				ctx,
				registry,
				func(
					OutcomeEncoding,
					OrderBook,
				) error {
					callbacks++
					return nil
				},
			)

			if err == nil {
				t.Fatal("expected session failure")
			}

			if ctx.Err() != nil {
				t.Fatalf("session failed to terminate promptly: %v", err)
			}

			if isRetryableStreamFailure(ctx, err) != tc.retryable {
				t.Fatalf(
					"incorrect retry classification: %v",
					err,
				)
			}

			if callbacks != 0 {
				t.Fatal("invalid snapshot reached consumer")
			}

			if client.admission.connections.InFlight() != 0 {
				t.Fatal("connection permit leaked")
			}

			if client.admission.subscriptions.InFlight() != 0 {
				t.Fatal("subscription permit leaked")
			}

			// Desired state must survive session failure.
			if registry.referenceCount(key) != 1 {
				t.Fatal("session failure removed consumer interest")
			}

			desired := registry.desired(Testnet)

			if len(desired) != 1 || desired[0] != 110741 {
				t.Fatal("desired subscription was lost")
			}

			select {
			case <-serverDone:
			case <-time.After(time.Second):
				t.Fatal("server connection did not terminate")
			}

			t.Logf("verified failure: %v", err)
		})
	}
}

func TestStreamDynamicCancellation(t *testing.T) {
	subscribed := make(chan struct{})
	serverDone := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			defer close(serverDone)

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

			_, _, err = conn.Read(ctx)
			if err != nil {
				t.Error(err)
				return
			}

			close(subscribed)

			// Deliberately withhold acknowledgement.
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

	result := make(chan error, 1)

	go func() {
		result <- client.streamDynamicOnce(
			ctx,
			registry,
			func(OutcomeEncoding, OrderBook) error {
				return errors.New("unexpected snapshot")
			},
		)
	}()

	select {
	case <-subscribed:
	case <-ctx.Done():
		cancel()
		<-result
		t.Fatal("subscription was not sent")
	}

	cancel()

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected cancellation result: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("session did not stop after cancellation")
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("pending subscription permit leaked")
	}

	if registry.referenceCount(key) != 1 {
		t.Fatal("cancellation removed consumer interest")
	}

	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server connection did not terminate")
	}
}
