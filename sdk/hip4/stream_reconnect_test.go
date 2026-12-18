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

func TestStreamReconnect(t *testing.T) {
	stop := errors.New("stream completed")

	var connections atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			attempt := connections.Add(1)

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

			_, request, err := conn.Read(ctx)
			if err != nil {
				t.Error(err)
				return
			}

			expected := `{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}`

			if string(request) != expected {
				t.Errorf("unexpected subscription: %s", request)
				return
			}

			// Simulate two temporary disconnections.
			if attempt <= 2 {
				return
			}

			message := `{"channel":"l2Book","data":{"coin":"#110741","time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`

			if err := conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(message),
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
	policy.InitialBackoff = time.Millisecond
	policy.MaxBackoff = 4 * time.Millisecond
	policy.JitterFraction = 0

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	received := 0

	err = client.streamOrderBookWithRetry(
		ctx,
		OutcomeEncoding(110741),
		policy,
		func(book OrderBook) error {
			received++

			if book.Network != Testnet ||
				book.Coin != Coin("#110741") {
				t.Error("incorrect snapshot identity")
			}

			return stop
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf("unexpected result: %v", err)
	}

	if got := connections.Load(); got != 3 {
		t.Fatalf("expected 3 connections, got %d", got)
	}

	if received != 1 {
		t.Fatalf("expected 1 snapshot, got %d", received)
	}
}

func TestStreamReconnectCancelledBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	err := waitStreamBackoff(ctx, time.Hour)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestStreamReconnectBackoffCompleted(t *testing.T) {
	err := waitStreamBackoff(
		context.Background(),
		time.Millisecond,
	)

	if err != nil {
		t.Fatal(err)
	}
}
