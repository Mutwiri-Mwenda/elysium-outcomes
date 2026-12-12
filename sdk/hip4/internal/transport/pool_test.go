package transport

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolDefaultConfiguration(t *testing.T) {
	pool := newHTTPTransport()
	defer pool.CloseIdleConnections()

	if pool.MaxIdleConns != DefaultMaxIdleConns {
		t.Fatal("incorrect maximum idle connections")
	}

	if pool.MaxIdleConnsPerHost != DefaultMaxIdleConnsPerHost {
		t.Fatal("incorrect per-host idle connection limit")
	}

	if pool.MaxConnsPerHost != DefaultMaxConnsPerHost {
		t.Fatal("incorrect per-host connection limit")
	}

	if pool.IdleConnTimeout != DefaultIdleConnTimeout {
		t.Fatal("incorrect idle connection timeout")
	}

	if pool.TLSHandshakeTimeout != DefaultTLSHandshakeTimeout {
		t.Fatal("incorrect TLS handshake timeout")
	}

	if pool.ExpectContinueTimeout != DefaultExpectContinueTimeout {
		t.Fatal("incorrect expect-continue timeout")
	}

	if pool.DisableKeepAlives {
		t.Fatal("keep-alive unexpectedly disabled")
	}

	if !pool.ForceAttemptHTTP2 {
		t.Fatal("HTTP/2 support unexpectedly disabled")
	}

	if pool.DialContext == nil {
		t.Fatal("missing context-aware dialer")
	}

	if pool.Proxy == nil {
		t.Fatal("missing proxy configuration")
	}
}

func TestPoolTransportIsolation(t *testing.T) {
	first, err := NewClient(Config{
		BaseURL: "https://example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer first.CloseIdleConnections()

	second, err := NewClient(Config{
		BaseURL: "https://example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseIdleConnections()

	firstPool, ok := first.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatal("first client has no dedicated transport")
	}

	secondPool, ok := second.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatal("second client has no dedicated transport")
	}

	if firstPool == secondPool {
		t.Fatal("clients unexpectedly share a transport")
	}

	if firstPool == http.DefaultTransport {
		t.Fatal("client uses the global default transport")
	}
}

func TestPoolSequentialConnectionReuse(t *testing.T) {
	var connections atomic.Int32
	var requests atomic.Int32

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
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

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()

	const total = 100

	for i := 0; i < total; i++ {
		resp, err := client.PostInfo(
			context.Background(),
			map[string]string{
				"type": "outcomeMeta",
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if resp.StatusCode != http.StatusOK {
			t.Fatal("unexpected response status")
		}
	}

	if requests.Load() != total {
		t.Fatal("incorrect request count")
	}

	if connections.Load() != 1 {
		t.Fatalf(
			"connections=%d, want 1",
			connections.Load(),
		)
	}

	t.Logf(
		"requests=%d TCP connections=%d",
		requests.Load(),
		connections.Load(),
	)
}

func TestPoolConcurrentConnectionReuse(t *testing.T) {
	const workers = 50
	const rounds = 5

	var connections atomic.Int32
	var requests atomic.Int32

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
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

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()

	for round := 0; round < rounds; round++ {
		var wg sync.WaitGroup

		start := make(chan struct{})
		results := make(chan error, workers)

		for i := 0; i < workers; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				<-start

				resp, err := client.PostInfo(
					context.Background(),
					map[string]string{
						"type": "outcomeMeta",
					},
				)

				if err != nil {
					results <- err
					return
				}

				if resp.StatusCode != http.StatusOK {
					results <- fmt.Errorf(
						"unexpected HTTP status: %d",
						resp.StatusCode,
					)
					return
				}

				results <- nil
			}()
		}

		close(start)
		wg.Wait()
		close(results)

		for err := range results {
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	expected := int32(workers * rounds)

	if requests.Load() != expected {
		t.Fatalf(
			"requests=%d, want %d",
			requests.Load(),
			expected,
		)
	}

	if connections.Load() > DefaultMaxConnsPerHost {
		t.Fatalf(
			"unexpected connection churn: %d",
			connections.Load(),
		)
	}

	if connections.Load() >= requests.Load() {
		t.Fatal("connection reuse was not observed")
	}

	t.Logf(
		"requests=%d TCP connections=%d",
		requests.Load(),
		connections.Load(),
	)
}

func TestPoolCloseIdleConnections(t *testing.T) {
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

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()

	payload := map[string]string{
		"type": "outcomeMeta",
	}

	_, err = client.PostInfo(
		context.Background(),
		payload,
	)
	if err != nil {
		t.Fatal(err)
	}

	if connections.Load() != 1 {
		t.Fatal("expected one initial connection")
	}

	client.CloseIdleConnections()

	_, err = client.PostInfo(
		context.Background(),
		payload,
	)
	if err != nil {
		t.Fatal(err)
	}

	if connections.Load() != 2 {
		t.Fatalf(
			"connections=%d, want 2",
			connections.Load(),
		)
	}
}

func TestPoolCleanupPreservesActiveRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)

			select {
			case <-release:
				fmt.Fprint(w, `{"value":42}`)

			case <-r.Context().Done():
			}
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	result := make(chan error, 1)

	go func() {
		resp, err := client.PostInfo(
			ctx,
			map[string]string{
				"type": "outcomeMeta",
			},
		)

		if err == nil && resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("unexpected response status")
		}

		result <- err
	}()

	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("request did not start")
	}

	client.CloseIdleConnections()

	close(release)

	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}

	case <-ctx.Done():
		t.Fatal("active request did not complete")
	}
}

func TestPoolNilCleanup(t *testing.T) {
	var nilClient *Client

	nilClient.CloseIdleConnections()

	var zeroClient Client

	zeroClient.CloseIdleConnections()
}
