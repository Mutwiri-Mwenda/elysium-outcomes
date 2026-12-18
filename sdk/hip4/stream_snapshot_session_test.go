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

func TestStreamSnapshotSessionLifecycle(t *testing.T) {
	disconnect := make(chan struct{})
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

			messages := []string{
				`{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}}`,
				`{"channel":"l2Book","data":{"coin":"#110741","time":1797514930932,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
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

			select {
			case <-disconnect:
			case <-ctx.Done():
				t.Error("disconnect signal not received")
			}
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

	store, err := newStreamSnapshotStore(
		10,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	store.now = func() time.Time {
		return time.UnixMilli(1797514930932)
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
		result <- client.streamSnapshotSession(
			ctx,
			registry,
			store,
		)
	}()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	var observed streamSnapshot

waitForSnapshot:
	for {
		snapshot, exists, fresh := store.get(key)

		if exists && fresh {
			observed = snapshot
			break waitForSnapshot
		}

		select {
		case err := <-result:
			t.Fatalf("session ended prematurely: %v", err)

		case <-ctx.Done():
			t.Fatal("snapshot was not received")

		case <-ticker.C:
		}
	}

	if observed.Book.Coin != "#110741" {
		t.Fatal("incorrect snapshot coin")
	}

	if observed.Book.Network != Testnet {
		t.Fatal("incorrect snapshot network")
	}

	if observed.Book.Asks()[0].Price != "0.47" {
		t.Fatal("incorrect snapshot price")
	}

	if observed.Book.Asks()[0].Quantity != "82.0" {
		t.Fatal("incorrect snapshot quantity")
	}

	if observed.Generation != 1 {
		t.Fatal("incorrect connection generation")
	}

	t.Log("Live snapshot populated store")

	close(disconnect)

	select {
	case err := <-result:
		if !isRetryableStreamFailure(ctx, err) {
			t.Fatalf(
				"expected transient transport failure: %v",
				err,
			)
		}

	case <-ctx.Done():
		t.Fatal("session did not terminate")
	}

	snapshot, exists, fresh := store.get(key)

	if !exists {
		t.Fatal("last known snapshot was lost")
	}

	if fresh {
		t.Fatal("disconnected snapshot marked fresh")
	}

	if !snapshot.ReceivedAt.Equal(observed.ReceivedAt) {
		t.Fatal("disconnect changed observation time")
	}

	if registry.referenceCount(key) != 1 {
		t.Fatal("consumer interest was lost")
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("subscription permit leaked")
	}

	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server did not terminate")
	}

	t.Log("Disconnected snapshot correctly marked stale")
}

func TestStreamSnapshotSessionInvalidInput(t *testing.T) {
	client, err := newTestStreamClient(
		StreamConfig{Network: Testnet},
	)
	if err != nil {
		t.Fatal(err)
	}

	registry, err := newStreamRegistry(
		client.admission,
	)
	if err != nil {
		t.Fatal(err)
	}

	store, err := newStreamSnapshotStore(
		10,
		time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	if err := client.streamSnapshotSession(
		ctx, nil, store,
	); err == nil {
		t.Fatal("accepted nil registry")
	}

	if err := client.streamSnapshotSession(
		ctx, registry, nil,
	); err == nil {
		t.Fatal("accepted nil store")
	}

	if err := client.streamSnapshotSession(
		nil, registry, store,
	); err == nil {
		t.Fatal("accepted nil context")
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	err = client.streamSnapshotSession(
		cancelled,
		registry,
		store,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected cancellation result: %v", err)
	}

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("invalid input opened a connection")
	}

	if store.size() != 0 {
		t.Fatal("invalid input populated snapshot store")
	}
}
