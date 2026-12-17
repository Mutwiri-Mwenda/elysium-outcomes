package hip4

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestStreamConnect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()

			ctx, cancel := context.WithTimeout(
				r.Context(), 5*time.Second,
			)
			defer cancel()

			_ = conn.Write(
				ctx,
				websocket.MessageText,
				[]byte("connected"),
			)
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

	messageType, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if messageType != websocket.MessageText {
		t.Fatal("expected text message")
	}

	if string(data) != "connected" {
		t.Fatalf("unexpected message: %q", data)
	}
}

func TestStreamConnectCancelled(t *testing.T) {
	client, err := newTestStreamClient(StreamConfig{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	conn, err := client.connect(ctx)
	if conn != nil {
		conn.CloseNow()
		t.Fatal("cancelled context returned a connection")
	}

	if err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestStreamConnectMessageLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()

			ctx, cancel := context.WithTimeout(
				r.Context(), 5*time.Second,
			)
			defer cancel()

			_ = conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(strings.Repeat("x", 1024)),
			)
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

	_, _, err = conn.Read(ctx)
	if err == nil {
		t.Fatal("expected oversized message rejection")
	}
}
