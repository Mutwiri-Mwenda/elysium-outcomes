package hip4

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestClientCloseIdleConnections(t *testing.T) {
	var connections atomic.Int32

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"value":42}`)
		}),
	)

	server.Config.ConnState = func(
		conn net.Conn,
		state http.ConnState,
	) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}

	server.Start()
	defer server.Close()

	client := newReadTestClient(t, server, 3)
	defer client.CloseIdleConnections()

	payload := map[string]string{
		"type": OperationL2Book,
		"coin": "#14911",
	}

	for i := 0; i < 10; i++ {
		result, err := executeReadInfo[readTestResponse](
			context.Background(),
			client,
			OperationL2Book,
			payload,
			false,
		)

		if err != nil {
			t.Fatal(err)
		}

		if result == nil || result.Value != 42 {
			t.Fatal("unexpected response")
		}
	}

	if connections.Load() != 1 {
		t.Fatal("connection was not reused")
	}

	client.CloseIdleConnections()

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		payload,
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("client unusable after cleanup")
	}

	if connections.Load() != 2 {
		t.Fatalf(
			"connections=%d, want 2",
			connections.Load(),
		)
	}
}

func TestClientConcurrentConnectionCleanup(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)
	defer client.CloseIdleConnections()

	var wg sync.WaitGroup

	const workers = 20

	results := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			client.CloseIdleConnections()

			result, err := executeReadInfo[readTestResponse](
				context.Background(),
				client,
				OperationL2Book,
				map[string]string{
					"type": OperationL2Book,
					"coin": "#14911",
				},
				false,
			)

			if err != nil {
				results <- err
				return
			}

			if result == nil || result.Value != 42 {
				results <- fmt.Errorf("unexpected response")
				return
			}

			results <- nil
		}()
	}

	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}
}

func TestClientNilConnectionCleanup(t *testing.T) {
	var nilClient *Client

	nilClient.CloseIdleConnections()

	var zeroClient Client

	zeroClient.CloseIdleConnections()
}
