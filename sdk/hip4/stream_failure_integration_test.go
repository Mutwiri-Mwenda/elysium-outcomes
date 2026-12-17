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

func TestStreamTransportFailureClassification(t *testing.T) {
	tests := []struct {
		name      string
		message   string
		binary    bool
		wantKind  streamFailureKind
		retryable bool
	}{
		{
			name:      "abrupt disconnect",
			wantKind:  streamFailureRead,
			retryable: true,
		},
		{
			name:     "oversized message",
			message:  strings.Repeat("x", 2048),
			wantKind: streamFailureRead,
		},
		{
			name:     "malformed JSON",
			message:  `{"channel":`,
			wantKind: streamFailureProtocol,
		},
		{
			name:     "binary message",
			message:  "unexpected binary data",
			binary:   true,
			wantKind: streamFailureProtocol,
		},
		{
			name:     "upstream rejection",
			message:  `{"channel":"error","data":"subscription rejected"}`,
			wantKind: streamFailureUpstream,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverDone := make(chan struct{})

			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					defer close(serverDone)

					conn, err := websocket.Accept(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer conn.CloseNow()

					ctx, cancel := context.WithTimeout(
						r.Context(),
						5*time.Second,
					)
					defer cancel()

					if _, _, err := conn.Read(ctx); err != nil {
						t.Error(err)
						return
					}

					if tt.message == "" {
						return
					}

					messageType := websocket.MessageText

					if tt.binary {
						messageType = websocket.MessageBinary
					}

					if err := conn.Write(
						ctx,
						messageType,
						[]byte(tt.message),
					); err != nil {
						t.Error(err)
						return
					}

					// Allow the client to process the message
					// before closing the server connection.
					_, _, _ = conn.Read(ctx)
				},
			))
			defer server.Close()

			client, err := newTestStreamClient(StreamConfig{
				Network:        Testnet,
				MaxMessageSize: 128,
			})
			if err != nil {
				t.Fatal(err)
			}

			client.endpoint = "ws" + strings.TrimPrefix(
				server.URL,
				"http",
			)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer cancel()

			err = client.streamOrderBookOnce(
				ctx,
				OutcomeEncoding(110741),
				func(book OrderBook) error {
					t.Error("unexpected order book")
					return errors.New("unexpected snapshot")
				},
			)

			var failure *streamFailure

			if !errors.As(err, &failure) {
				t.Fatalf("expected typed failure, got %v", err)
			}

			if failure.kind != tt.wantKind {
				t.Fatalf(
					"expected kind %d, got %d: %v",
					tt.wantKind,
					failure.kind,
					err,
				)
			}

			retryable := isRetryableStreamFailure(ctx, err)

			t.Logf(
				"error=%v closeStatus=%v retryable=%v",
				err,
				websocket.CloseStatus(err),
				retryable,
			)

			if retryable != tt.retryable {
				t.Fatalf(
					"expected retryable=%v, got %v",
					tt.retryable,
					retryable,
				)
			}

			select {
			case <-serverDone:
			case <-time.After(5 * time.Second):
				t.Fatal("server connection was not released")
			}
		})
	}
}
