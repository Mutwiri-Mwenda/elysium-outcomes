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

func TestStreamOrderBookOnce(t *testing.T) {
	stop := errors.New("test stream complete")

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.CloseNow()

			ctx, cancel := context.WithTimeout(
				r.Context(), 5*time.Second,
			)
			defer cancel()

			messageType, request, err := conn.Read(ctx)
			if err != nil {
				t.Error(err)
				return
			}

			expected := `{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}`

			if messageType != websocket.MessageText ||
				string(request) != expected {
				t.Errorf("unexpected subscription: %s", request)
				return
			}

			messages := []string{
				`{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}}`,
				`{"channel":"l2Book","data":{"coin":"#110741","time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
				`{"channel":"l2Book","data":{"coin":"#110741","time":1797501963954,"levels":[[],[{"px":"0.48","sz":"80.0","n":1}]]}}`,
			}

			for _, message := range messages {
				err := conn.Write(
					ctx,
					websocket.MessageText,
					[]byte(message),
				)
				if err != nil {
					t.Error(err)
					return
				}
			}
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
		server.URL, "http",
	)

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer cancel()

	var books []OrderBook

	err = client.streamOrderBookOnce(
		ctx,
		OutcomeEncoding(110741),
		func(book OrderBook) error {
			books = append(books, book)

			if len(books) == 2 {
				return stop
			}

			return nil
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf("unexpected stream result: %v", err)
	}

	if len(books) != 2 {
		t.Fatalf("expected two snapshots, got %d", len(books))
	}

	for _, book := range books {
		if book.Network != Testnet ||
			book.Coin != Coin("#110741") {
			t.Fatal("incorrect snapshot identity")
		}
	}

	first, err := books[0].BestAsk()
	if err != nil {
		t.Fatal(err)
	}

	second, err := books[1].BestAsk()
	if err != nil {
		t.Fatal(err)
	}

	if first.Price != Decimal("0.47") ||
		second.Price != Decimal("0.48") {
		t.Fatal("incorrect streamed prices")
	}
}

func TestStreamOrderBookSessionHeartbeat(t *testing.T) {
	stop := errors.New("heartbeat integration complete")

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.CloseNow()

			ctx, cancel := context.WithTimeout(
				r.Context(), 5*time.Second,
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

			// No market data is sent until the client
			// proves it can send a heartbeat while reading.
			_, heartbeat, err := conn.Read(ctx)
			if err != nil {
				t.Error(err)
				return
			}

			if string(heartbeat) != `{"method":"ping"}` {
				t.Errorf("unexpected heartbeat: %s", heartbeat)
				return
			}

			messages := []string{
				`{"channel":"pong"}`,
				`{"channel":"l2Book","data":{"coin":"#110741","time":1797501956581,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
			}

			for _, message := range messages {
				err := conn.Write(
					ctx,
					websocket.MessageText,
					[]byte(message),
				)
				if err != nil {
					t.Error(err)
					return
				}
			}

			// Keep the server alive until the client
			// terminates the session.
			for {
				if _, _, err := conn.Read(ctx); err != nil {
					return
				}
			}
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
		server.URL, "http",
	)

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer cancel()

	received := 0

	err = client.streamOrderBookSession(
		ctx,
		OutcomeEncoding(110741),
		100*time.Millisecond,
		func(book OrderBook) error {
			received++
			return stop
		},
	)

	if !errors.Is(err, stop) {
		t.Fatalf("unexpected session result: %v", err)
	}

	if received != 1 {
		t.Fatalf("expected one snapshot, got %d", received)
	}
}

func TestStreamOrderBookSessionFailures(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    string
	}{
		{
			name: "upstream disconnect",
			want: "read market stream",
		},
		{
			name:    "malformed JSON",
			message: `{"channel":`,
		},
		{
			name:    "upstream error",
			message: `{"channel":"error","data":"subscription rejected"}`,
			want:    "upstream stream error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					conn, err := websocket.Accept(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer conn.CloseNow()

					ctx, cancel := context.WithTimeout(
						r.Context(), 5*time.Second,
					)
					defer cancel()

					if _, _, err := conn.Read(ctx); err != nil {
						t.Error(err)
						return
					}

					if tt.message != "" {
						if err := conn.Write(
							ctx,
							websocket.MessageText,
							[]byte(tt.message),
						); err != nil {
							t.Error(err)
						}
					}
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
				server.URL, "http",
			)

			ctx, cancel := context.WithTimeout(
				context.Background(), 5*time.Second,
			)
			defer cancel()

			received := 0

			err = client.streamOrderBookOnce(
				ctx,
				OutcomeEncoding(110741),
				func(book OrderBook) error {
					received++
					return nil
				},
			)

			if err == nil {
				t.Fatal("expected session failure")
			}

			if tt.want != "" &&
				!strings.Contains(err.Error(), tt.want) {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.name == "malformed JSON" &&
				!errors.Is(err, ErrInvalidDomainModel) {
				t.Fatalf("expected domain error, got %v", err)
			}

			if received != 0 {
				t.Fatal("invalid session delivered snapshots")
			}
		})
	}
}

func TestStreamOrderBookSessionTermination(t *testing.T) {
	tests := []struct {
		name        string
		readTimeout time.Duration
		cancel      bool
		want        error
	}{
		{
			name:        "read timeout",
			readTimeout: 200 * time.Millisecond,
			want:        context.DeadlineExceeded,
		},
		{
			name:        "caller cancellation",
			readTimeout: 5 * time.Second,
			cancel:      true,
			want:        context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subscribed := make(chan struct{})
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
						r.Context(), 5*time.Second,
					)
					defer cancel()

					if _, _, err := conn.Read(ctx); err != nil {
						t.Error(err)
						return
					}

					close(subscribed)

					// Remain silent until the client disconnects.
					for {
						if _, _, err := conn.Read(ctx); err != nil {
							return
						}
					}
				},
			))
			defer server.Close()

			client, err := newTestStreamClient(StreamConfig{
				Network:     Testnet,
				ReadTimeout: tt.readTimeout,
			})
			if err != nil {
				t.Fatal(err)
			}

			client.endpoint = "ws" + strings.TrimPrefix(
				server.URL, "http",
			)

			ctx, cancel := context.WithTimeout(
				context.Background(), 3*time.Second,
			)
			defer cancel()

			done := make(chan error, 1)

			go func() {
				done <- client.streamOrderBookOnce(
					ctx,
					OutcomeEncoding(110741),
					func(book OrderBook) error {
						return errors.New("unexpected snapshot")
					},
				)
			}()

			select {
			case <-subscribed:
			case <-ctx.Done():
				t.Fatal("subscription was not received")
			}

			if tt.cancel {
				cancel()
			}

			select {
			case err := <-done:
				if !errors.Is(err, tt.want) {
					t.Fatalf(
						"expected %v, got %v",
						tt.want, err,
					)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("stream failed to terminate")
			}

			select {
			case <-serverDone:
			case <-time.After(5 * time.Second):
				t.Fatal("connection was not released")
			}
		})
	}
}
