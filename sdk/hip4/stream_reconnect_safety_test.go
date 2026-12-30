package hip4

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestStreamReconnectSafety(t *testing.T) {
	stop := errors.New("consumer stopped")

	tests := []struct {
		name        string
		message     string
		consumerErr error
		wantCount   int32
		wantError   string
	}{
		{
			name:      "retry budget exhausted",
			wantCount: 3,
			wantError: "retry budget exhausted",
		},
		{
			name:      "malformed payload",
			message:   `{"channel":`,
			wantCount: 1,
			wantError: "decode stream envelope",
		},
		{
			name:      "upstream rejection",
			message:   `{"channel":"error","data":"rejected"}`,
			wantCount: 1,
			wantError: "upstream stream error",
		},
		{
			name:        "consumer termination",
			message:     `{"channel":"l2Book","data":{"coin":"#110741","time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
			consumerErr: stop,
			wantCount:   1,
			wantError:   "deliver order book",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var connections atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					connections.Add(1)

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

					if err := conn.Write(
						ctx,
						websocket.MessageText,
						[]byte(tt.message),
					); err != nil {
						t.Error(err)
						return
					}

					_, _, _ = conn.Read(ctx)
				},
			))
			defer server.Close()

			client, err := newTestStreamClient(StreamConfig{
				Network: Testnet,
			})
			if err != nil {
				t.Fatal(err)
			}

			client.endpoint = "ws" + strings.TrimPrefix(
				server.URL,
				"http",
			)

			policy := defaultStreamRetryPolicy()
			policy.MaxAttempts = 3
			policy.InitialBackoff = time.Millisecond
			policy.MaxBackoff = 4 * time.Millisecond
			policy.JitterFraction = 0

			ctx, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)
			defer cancel()

			err = client.streamOrderBookWithRetry(
				ctx,
				OutcomeEncoding(110741),
				policy,
				func(book OrderBook) error {
					return tt.consumerErr
				},
			)

			if err == nil ||
				!strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("unexpected error: %v", err)
			}

			if got := connections.Load(); got != tt.wantCount {
				t.Fatalf(
					"expected %d connections, got %d",
					tt.wantCount,
					got,
				)
			}

			if tt.consumerErr != nil &&
				!errors.Is(err, tt.consumerErr) {
				t.Fatal("consumer error was not preserved")
			}
		})
	}
}

func TestStreamReconnectActiveBackoffCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	done := make(chan error, 1)

	go func() {
		done <- waitStreamBackoff(ctx, time.Hour)
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}

	case <-time.After(time.Second):
		t.Fatal("backoff did not respond to cancellation")
	}
}
