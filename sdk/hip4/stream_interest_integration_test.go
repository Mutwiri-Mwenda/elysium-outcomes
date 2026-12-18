package hip4

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/coder/websocket"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestMarketInterestReacquireReconnect(t *testing.T) {
	var connections atomic.Int32
	stale := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		number := connections.Add(1)
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var request streamRequest
		if json.Unmarshal(raw, &request) != nil {
			return
		}
		ack := fmt.Sprintf(`{"channel":"subscriptionResponse","data":%s}`, raw)
		if conn.Write(ctx, websocket.MessageText, []byte(ack)) != nil {
			return
		}
		send := func(timestamp uint64) {
			conn.Write(ctx, websocket.MessageText, []byte(fmt.Sprintf(`{"channel":"l2Book","data":{"coin":"#110741","time":%d,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`, timestamp)))
		}
		if number == 1 {
			send(1797514930930)
			select {
			case <-stale:
			case <-ctx.Done():
				return
			}
			// A delayed ACK and book belong to the old physical session, even while
			// the logical key is present again with a different generation.
			conn.Write(ctx, websocket.MessageText, []byte(ack))
			send(1797514930931)
		} else {
			send(1797514930932)
		}
		conn.Read(ctx)
	}))
	defer server.Close()
	stream, client := newMarketIntegrationStream(t, server.URL)
	defer stream.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- stream.Run(ctx) }()
	first, err := stream.Subscribe(ctx, Testnet, 110741)
	if err != nil {
		t.Fatal(err)
	}
	waitMarketObservation(t, ctx, first, 1797514930930)
	generation := first.generation
	first.Close()
	next, err := stream.Subscribe(ctx, Testnet, 110741)
	if err != nil {
		t.Fatal(err)
	}
	if next.generation <= generation {
		t.Fatal("interest generation reused")
	}
	close(stale)
	got := waitMarketObservation(t, ctx, next, 1797514930932)
	if got.InterestGeneration != next.generation || got.Generation < 2 || connections.Load() != 2 {
		t.Fatalf("incorrect reconnect attribution: %+v, connections %d", got, connections.Load())
	}
	next.Close()
	cancel()
	<-done
	if client.admission.connections.InFlight() != 0 || client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("reconnect leaked physical permits")
	}
}
