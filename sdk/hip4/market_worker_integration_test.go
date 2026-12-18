package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func newMarketIntegrationStream(
	t *testing.T,
	serverURL string,
) (*MarketStream, *StreamClient) {
	t.Helper()

	stream, err := NewMarketStream(
		MarketStreamConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	client, err := newTestStreamClient(
		StreamConfig{Network: Testnet},
	)
	if err != nil {
		t.Fatal(err)
	}

	client.endpoint = "ws" +
		strings.TrimPrefix(serverURL, "http")

	stream.clients[Testnet] = client
	stream.clients[Mainnet].admission = client.admission

	registry, err := newStreamRegistry(
		client.admission,
	)
	if err != nil {
		t.Fatal(err)
	}

	registry.store = stream.store
	stream.registry = registry

	stream.store.now = func() time.Time {
		return time.UnixMilli(1797514930932)
	}

	return stream, client
}

func waitMarketObservation(
	t *testing.T,
	ctx context.Context,
	subscription *MarketSubscription,
	expectedTime uint64,
) MarketObservation {
	t.Helper()

	for {
		observation, exists := subscription.Latest()

		if exists &&
			observation.Fresh &&
			observation.Book.Time == expectedTime {
			return observation
		}

		select {
		case _, open := <-subscription.Updates():
			if !open {
				t.Fatal("subscription closed unexpectedly")
			}

		case <-ctx.Done():
			t.Fatal("observation deadline exceeded")
		}
	}
}

func TestMarketWorkerIntegrationDelivery(t *testing.T) {
	var connections atomic.Int32
	var subscriptions atomic.Int32

	sendSecond := make(chan struct{})
	serverDone := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if connections.Add(1) != 1 {
				t.Error("unexpected additional connection")
				http.Error(
					w,
					"duplicate connection",
					http.StatusServiceUnavailable,
				)
				return
			}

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

			_, data, err := conn.Read(ctx)
			if err != nil {
				t.Error(err)
				return
			}

			var request streamRequest

			if err := json.Unmarshal(
				data, &request,
			); err != nil {
				t.Error(err)
				return
			}

			if request.Method != streamMethodSubscribe ||
				request.Subscription.Type != "l2Book" ||
				request.Subscription.Coin != "#110741" {
				t.Errorf(
					"unexpected subscription: %+v",
					request,
				)
				return
			}

			subscriptions.Add(1)

			messages := []string{
				`{"channel":"subscriptionResponse","data":{"method":"subscribe","subscription":{"type":"l2Book","coin":"#110741"}}}`,
				`{"channel":"l2Book","data":{"coin":"#110741","time":1797514930932,"levels":[[],[{"px":"0.47","sz":"82.0","n":1}]]}}`,
			}

			for _, message := range messages {
				if err := conn.Write(
					ctx,
					websocket.MessageText,
					[]byte(message),
				); err != nil {
					t.Error(err)
					return
				}
			}

			select {
			case <-sendSecond:
			case <-ctx.Done():
				t.Error("second snapshot not requested")
				return
			}

			second := `{"channel":"l2Book","data":{"coin":"#110741","time":1797514930933,"levels":[[],[{"px":"0.48","sz":"80.0","n":1}]]}}`

			if err := conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(second),
			); err != nil {
				t.Error(err)
				return
			}

			// No additional subscription operation
			// should occur before shutdown.
			_, data, err = conn.Read(ctx)

			if err == nil {
				t.Errorf(
					"unexpected additional request: %s",
					data,
				)
			}

			if ctx.Err() != nil {
				t.Error("client did not close connection")
			}
		}),
	)
	defer server.Close()

	stream, client := newMarketIntegrationStream(
		t, server.URL,
	)
	defer stream.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	done := make(chan error, 1)

	go func() {
		done <- stream.Run(ctx)
	}()

	// Wait across two supervisor polling intervals.
	select {
	case <-time.After(
		2 * marketWorkerInterestInterval,
	):
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	if connections.Load() != 0 {
		t.Fatal("connection opened without interest")
	}

	first, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	second, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	a := waitMarketObservation(
		t, ctx, first, 1797514930932,
	)

	b := waitMarketObservation(
		t, ctx, second, 1797514930932,
	)

	for _, observation := range []MarketObservation{
		a, b,
	} {
		if observation.Book.Network != Testnet ||
			observation.Book.Coin != "#110741" ||
			observation.Book.Asks()[0].Price != "0.47" ||
			observation.Book.Asks()[0].Quantity != "82.0" {
			t.Fatal("incorrect public observation")
		}
	}

	if connections.Load() != 1 ||
		subscriptions.Load() != 1 {
		t.Fatal("consumer subscriptions were not deduplicated")
	}

	if client.admission.connections.InFlight() != 1 {
		t.Fatal("incorrect connection permit count")
	}

	if client.admission.subscriptions.InFlight() != 1 {
		t.Fatal("incorrect physical subscription count")
	}

	status, err := stream.Status(Testnet)
	if err != nil {
		t.Fatal(err)
	}

	if status.State != MarketWorkerRunning {
		t.Fatal("testnet worker is not running")
	}

	t.Log("Two consumers share one upstream subscription")

	first.Close()

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	if stream.registry.referenceCount(key) != 1 {
		t.Fatal("closing first consumer removed second")
	}

	close(sendSecond)

	observation := waitMarketObservation(
		t, ctx, second, 1797514930933,
	)

	if observation.Book.Asks()[0].Price != "0.48" {
		t.Fatal("remaining consumer missed price update")
	}

	if _, exists := first.Latest(); exists {
		t.Fatal("closed consumer exposed observation")
	}

	t.Log("Remaining consumer received subsequent snapshot")

	stream.Close()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected Run result: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("Run did not terminate")
	}

	requireMarketSubscriptionClosed(
		t, second, "shutdown left consumer open",
	)

	if client.admission.connections.InFlight() != 0 {
		t.Fatal("connection permit leaked")
	}

	if client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("physical subscription permit leaked")
	}

	if stream.registry.referenceCount(key) != 0 {
		t.Fatal("consumer reference leaked")
	}

	if stream.store.notifier.size() != 0 {
		t.Fatal("notification watcher leaked")
	}

	_, exists, fresh := stream.store.get(key)

	if exists && fresh {
		t.Fatal("shutdown left a fresh snapshot")
	}

	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server connection did not terminate")
	}

	t.Log("Public shutdown released all streaming resources")
}

func TestMarketWorkerIntegrationFailure(t *testing.T) {
	var connections atomic.Int32

	serverDone := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if connections.Add(1) != 1 {
				t.Error("terminal failure triggered reconnect")
				http.Error(
					w,
					"unexpected connection",
					http.StatusServiceUnavailable,
				)
				return
			}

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

			message := `{"channel":"error","data":"subscription rejected"}`

			if err := conn.Write(
				ctx,
				websocket.MessageText,
				[]byte(message),
			); err != nil {
				t.Error(err)
				return
			}

			_, _, _ = conn.Read(ctx)
		}),
	)
	defer server.Close()

	stream, client := newMarketIntegrationStream(
		t, server.URL,
	)
	defer stream.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	subscription, err := stream.Subscribe(
		ctx, Testnet, 110741,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer subscription.Close()

	done := make(chan error, 1)

	go func() {
		done <- stream.Run(ctx)
	}()

	var failure error

waitForFailure:
	for {
		status, err := stream.Status(Testnet)
		if err != nil {
			t.Fatal(err)
		}

		if status.State == MarketWorkerFailed {
			failure = status.Err
			break waitForFailure
		}

		select {
		case _, open := <-subscription.Updates():
			if !open {
				t.Fatal("worker failure closed consumer")
			}

		case <-ctx.Done():
			t.Fatal("worker failure was not reported")
		}
	}

	if failure == nil {
		t.Fatal("failed worker has no error")
	}

	if isRetryableStreamFailure(ctx, failure) {
		t.Fatal("terminal upstream failure marked retryable")
	}

	if _, exists := subscription.Latest(); exists {
		t.Fatal("rejected subscription produced observation")
	}

	if client.admission.connections.InFlight() != 0 ||
		client.admission.subscriptions.InFlight() != 0 {
		t.Fatal("failed worker leaked physical permits")
	}

	key := streamSubscriptionKey{
		Network:  Testnet,
		Encoding: 110741,
	}

	if stream.registry.referenceCount(key) != 1 {
		t.Fatal("worker failure removed consumer interest")
	}

	mainnet, err := stream.Status(Mainnet)
	if err != nil {
		t.Fatal(err)
	}

	if mainnet.State == MarketWorkerFailed {
		t.Fatal("testnet failure affected mainnet")
	}

	select {
	case err := <-done:
		t.Fatalf("network failure stopped entire stream: %v", err)
	default:
	}

	t.Logf("Terminal upstream failure reported: %v", failure)

	stream.Close()

	select {
	case err := <-done:
		if !errors.Is(err, failure) {
			t.Fatal(fmt.Errorf(
				"Run lost worker failure: %w",
				err,
			))
		}
	case <-ctx.Done():
		t.Fatal("stream did not terminate")
	}

	if connections.Load() != 1 {
		t.Fatal("terminal failure caused reconnection")
	}

	if stream.registry.referenceCount(key) != 0 ||
		stream.store.notifier.size() != 0 {
		t.Fatal("shutdown leaked consumer resources")
	}

	select {
	case <-serverDone:
	case <-time.After(time.Second):
		t.Fatal("server did not terminate")
	}
}
