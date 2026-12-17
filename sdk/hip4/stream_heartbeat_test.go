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

func TestStreamHeartbeat(t *testing.T) {
	received := make(chan string, 1)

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

			messageType, data, err := conn.Read(ctx)
			if err != nil {
				t.Error(err)
				return
			}

			if messageType != websocket.MessageText {
				t.Error("expected text heartbeat")
				return
			}

			received <- string(data)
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

	conn, err := client.connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)

	done := make(chan error, 1)

	go func() {
		done <- client.runHeartbeat(
			heartbeatCtx,
			conn,
			100*time.Millisecond,
		)
	}()

	defer func() {
		stopHeartbeat()

		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("unexpected heartbeat result: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("heartbeat did not terminate")
		}
	}()

	select {
	case message := <-received:
		if message != `{"method":"ping"}` {
			t.Fatalf("unexpected heartbeat: %s", message)
		}

	case <-ctx.Done():
		t.Fatal("heartbeat was not received")
	}
}

func TestStreamHeartbeatInvalidInterval(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, interval := range []time.Duration{
		0,
		-time.Second,
	} {
		err := client.runHeartbeat(
			context.Background(),
			nil,
			interval,
		)

		if err == nil ||
			err.Error() != "heartbeat interval must be positive" {
			t.Fatalf("unexpected validation result: %v", err)
		}
	}
}

func TestStreamHeartbeatMissingConnection(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = client.runHeartbeat(
		context.Background(),
		nil,
		time.Second,
	)

	if err == nil {
		t.Fatal("expected missing connection error")
	}
}
