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

func TestStreamMultiplexSafety(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    error
	}{
		{
			name:    "unexpected acknowledgement",
			payload: `{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110751"}}}`,
			want:    ErrStreamUnexpectedSubscription,
		},
		{
			name:    "unexpected unsubscribe",
			payload: `{"channel":"subscriptionResponse","data":{"method":"unsubscribe","subscription":{"type":"l2Book","coin":"#110741"}}}`,
			want:    ErrStreamUnexpectedSubscription,
		},
		{
			name:    "invalid acknowledgement type",
			payload: `{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"bbo","coin":"#110741"}}}`,
			want:    ErrInvalidDomainModel,
		},
		{
			name:    "missing acknowledgement coin",
			payload: `{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book"}}}`,
			want:    ErrInvalidDomainModel,
		},
		{
			name:    "invalid acknowledgement method",
			payload: `{"channel":"subscriptionResponse","data":{"method":"invalid","subscription":{"type":"l2Book","coin":"#110741"}}}`,
			want:    ErrInvalidDomainModel,
		},
		{
			name:    "snapshot before acknowledgement",
			payload: `{"channel":"l2Book","data":{"coin":"#110741","time":1797513953737,"levels":[[],[]]}}`,
			want:    ErrStreamUnexpectedSubscription,
		},
		{
			name:    "malformed acknowledgement",
			payload: `{"channel":"subscriptionResponse","data":null}`,
			want:    ErrInvalidDomainModel,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			serverDone := make(chan struct{})

			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					defer close(serverDone)

					conn, err := websocket.Accept(w, r, nil)
					if err != nil {
						return
					}
					defer conn.CloseNow()

					ctx, cancel := context.WithTimeout(
						context.Background(),
						5*time.Second,
					)
					defer cancel()

					if _, _, err := conn.Read(ctx); err != nil {
						return
					}

					if err := conn.Write(
						ctx,
						websocket.MessageText,
						[]byte(tc.payload),
					); err != nil {
						return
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

			delivered := 0

			err = client.streamMultiplexOnce(
				ctx,
				[]OutcomeEncoding{110741},
				func(encoding OutcomeEncoding, book OrderBook) error {
					delivered++
					return nil
				},
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf(
					"expected %v, got %v",
					tc.want,
					err,
				)
			}

			if delivered != 0 {
				t.Fatal("invalid snapshot reached consumer")
			}

			if isRetryableStreamFailure(ctx, err) {
				t.Fatal("protocol failure must not retry")
			}

			if client.admission.connections.InFlight() != 0 {
				t.Fatal("connection permit leaked")
			}

			if client.admission.subscriptions.InFlight() != 0 {
				t.Fatal("subscription permit leaked")
			}

			select {
			case <-serverDone:
			case <-ctx.Done():
				t.Fatal("server connection did not terminate")
			}
		})
	}
}
