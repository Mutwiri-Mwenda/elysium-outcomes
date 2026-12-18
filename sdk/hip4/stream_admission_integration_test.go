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
	"golang.org/x/time/rate"
)

func TestStreamAdmissionFailedDial(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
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

	client.admission.connectionRate = rate.NewLimiter(0, 1)

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer cancel()

	managed, err := client.connectAdmitted(ctx)
	if err == nil {
		managed.Close()
		t.Fatal("expected dial failure")
	}

	if got := client.admission.connections.InFlight(); got != 0 {
		t.Fatalf("connection permit leaked: %d", got)
	}

	_, err = client.connectAdmitted(ctx)
	if !errors.Is(err, ErrStreamConnectionRate) {
		t.Fatalf("expected exhausted connection rate, got %v", err)
	}
}

func TestStreamAdmissionSessionRelease(t *testing.T) {
	stop := errors.New("consumer finished")

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()

			ctx, cancel := context.WithTimeout(
				context.Background(), 5*time.Second,
			)
			defer cancel()

			if _, _, err := conn.Read(ctx); err != nil {
				return
			}

			_ = conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(`{"channel":"l2Book","data":{"coin":"#110741","time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`),
			)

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

	encoding, err := EncodeOutcome(11074, 1)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer cancel()

	err = client.streamOrderBookOnce(
		ctx,
		encoding,
		func(book OrderBook) error {
			if client.admission.connections.InFlight() != 1 {
				t.Error("connection permit not held")
			}

			if client.admission.subscriptions.InFlight() != 1 {
				t.Error("subscription permit not held")
			}

			return stop
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf("expected consumer termination, got %v", err)
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}
}

func TestStreamAdmissionRejectedConnection(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			http.Error(w, "unexpected request", http.StatusBadRequest)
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

	ctx := context.Background()

	for i := 0; i < defaultStreamMaxConnections; i++ {
		release, err := client.admission.acquireConnection(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}

	encoding, err := EncodeOutcome(11074, 1)
	if err != nil {
		t.Fatal(err)
	}

	err = client.streamOrderBookOnce(
		ctx,
		encoding,
		func(book OrderBook) error {
			return nil
		},
	)

	if !errors.Is(err, ErrStreamConnectionCapacity) {
		t.Fatalf("expected capacity rejection, got %v", err)
	}

	if requests.Load() != 0 {
		t.Fatal("rejected connection reached upstream")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked after rejection")
	}

	if isRetryableStreamFailure(ctx, err) {
		t.Fatal("admission rejection must not trigger retry")
	}
}

func TestStreamAdmissionRejectedMessage(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	client.admission.messageRate = rate.NewLimiter(0, 1)

	ctx := context.Background()

	if err := client.admission.admitMessage(ctx); err != nil {
		t.Fatal(err)
	}

	// A nil connection deliberately verifies that admission
	// rejects the operation before accessing the transport.
	err = client.writeStreamMessage(
		ctx,
		nil,
		[]byte(`{"method":"ping"}`),
	)

	if !errors.Is(err, ErrStreamMessageRate) {
		t.Fatalf("expected message rejection, got %v", err)
	}
}
