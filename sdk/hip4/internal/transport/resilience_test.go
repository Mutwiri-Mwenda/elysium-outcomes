package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPostInfoConcurrentRequests(t *testing.T) {
	const requests = 100

	var received atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload struct {
				ID int `json:"id"`
			}

			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			received.Add(1)

			w.Header().Set("Content-Type", "application/json")

			_ = json.NewEncoder(w).Encode(payload)
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	var wg sync.WaitGroup

	failures := make(chan error, requests)

	for i := 0; i < requests; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			resp, err := client.PostInfo(
				ctx,
				map[string]int{"id": id},
			)
			if err != nil {
				failures <- fmt.Errorf(
					"request %d: %w",
					id,
					err,
				)
				return
			}

			if resp.StatusCode != http.StatusOK {
				failures <- fmt.Errorf(
					"request %d returned HTTP %d",
					id,
					resp.StatusCode,
				)
				return
			}

			var result struct {
				ID int `json:"id"`
			}

			if err := json.Unmarshal(resp.Body, &result); err != nil {
				failures <- err
				return
			}

			if result.ID != id {
				failures <- fmt.Errorf(
					"response isolation failed: got %d, want %d",
					result.ID,
					id,
				)
			}
		}(i)
	}

	wg.Wait()
	close(failures)

	for err := range failures {
		t.Error(err)
	}

	if got := received.Load(); got != requests {
		t.Fatalf(
			"received %d requests, want %d",
			got,
			requests,
		)
	}
}

func TestPostInfoInFlightCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)

			close(started)

			select {
			case <-r.Context().Done():
			case <-release:
			}
		}),
	)
	defer server.Close()
	defer close(release)

	client, err := NewClient(Config{
		BaseURL: server.URL,
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type result struct {
		response *Response
		err      error
	}

	done := make(chan result, 1)

	go func() {
		resp, err := client.PostInfo(
			ctx,
			map[string]string{"type": "outcomeMeta"},
		)

		done <- result{
			response: resp,
			err:      err,
		}
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request never reached server")
	}

	cancel()

	select {
	case got := <-done:
		if got.response != nil {
			t.Fatal("expected nil response")
		}

		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf(
				"expected context cancellation, got %v",
				got.err,
			)
		}

		var target *TransportError

		if !errors.As(got.err, &target) {
			t.Fatal("expected TransportError")
		}

		if target.Kind != ErrorKindNetwork {
			t.Fatal("incorrect error classification")
		}

	case <-time.After(3 * time.Second):
		t.Fatal("cancelled request did not terminate")
	}
}

func TestPostInfoInterruptedResponse(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100")

			w.WriteHeader(http.StatusOK)

			_, _ = w.Write([]byte(`{"outcomes":`))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		context.Background(),
		map[string]string{"type": "outcomeMeta"},
	)

	if resp != nil {
		t.Fatal("incomplete response must not be returned")
	}

	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected unexpected EOF, got %v", err)
	}

	var target *TransportError

	if !errors.As(err, &target) {
		t.Fatal("expected TransportError")
	}

	if target.Kind != ErrorKindResponse {
		t.Fatal("incorrect error classification")
	}
}

func TestPostInfoRedirectProtection(t *testing.T) {
	statuses := []int{
		http.StatusMovedPermanently,
		http.StatusFound,
		http.StatusSeeOther,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
	}

	for _, status := range statuses {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var destinationCalls atomic.Int64

			destination := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					destinationCalls.Add(1)
					_, _ = w.Write([]byte(`{}`))
				}),
			)
			defer destination.Close()

			source := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set(
						"Location",
						destination.URL,
					)

					w.WriteHeader(status)
				}),
			)
			defer source.Close()

			client, err := NewClient(Config{
				BaseURL: source.URL,
			})
			if err != nil {
				t.Fatal(err)
			}

			resp, err := client.PostInfo(
				context.Background(),
				map[string]string{"type": "outcomeMeta"},
			)
			if err != nil {
				t.Fatal(err)
			}

			if resp.StatusCode != status {
				t.Fatalf(
					"got status %d, want %d",
					resp.StatusCode,
					status,
				)
			}

			if destinationCalls.Load() != 0 {
				t.Fatal("redirect was unexpectedly followed")
			}
		})
	}
}

func TestPostInfoConnectionFailure(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
	)

	endpoint := server.URL
	server.Close()

	client, err := NewClient(Config{
		BaseURL: endpoint,
		Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		context.Background(),
		map[string]string{"type": "outcomeMeta"},
	)

	if resp != nil {
		t.Fatal("expected nil response")
	}

	var target *TransportError

	if !errors.As(err, &target) {
		t.Fatalf("expected TransportError, got %v", err)
	}

	if target.Kind != ErrorKindNetwork {
		t.Fatal("incorrect error classification")
	}

	var underlying *url.Error

	if !errors.As(err, &underlying) {
		t.Fatal("underlying network error was not preserved")
	}
}

func TestPostInfoTypedResponseTooLarge(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", 65)))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL:         server.URL,
		MaxResponseSize: 64,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		context.Background(),
		map[string]string{"type": "outcomeMeta"},
	)

	if resp != nil {
		t.Fatal("expected nil response")
	}

	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected oversized response error, got %v", err)
	}

	var target *ResponseTooLargeError

	if !errors.As(err, &target) {
		t.Fatal("expected ResponseTooLargeError")
	}

	if target.Limit != 64 {
		t.Fatal("incorrect response size limit")
	}
}

func TestPostInfoRequestErrorClassification(t *testing.T) {
	var received atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			received.Add(1)
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		context.Background(),
		make(chan int),
	)

	if resp != nil {
		t.Fatal("expected nil response")
	}

	var target *TransportError

	if !errors.As(err, &target) {
		t.Fatal("expected TransportError")
	}

	if target.Kind != ErrorKindRequest {
		t.Fatal("incorrect error classification")
	}

	var underlying *json.UnsupportedTypeError

	if !errors.As(err, &underlying) {
		t.Fatal("original JSON error was not preserved")
	}

	if received.Load() != 0 {
		t.Fatal("invalid request reached upstream server")
	}
}

func TestTransportErrorDoesNotExposeCause(t *testing.T) {
	cause := errors.New("sensitive-upstream-information")

	err := &TransportError{
		Kind:  ErrorKindNetwork,
		Stage: "execute request",
		Cause: cause,
	}

	if strings.Contains(err.Error(), cause.Error()) {
		t.Fatal("transport error exposes underlying information")
	}

	if !errors.Is(err, cause) {
		t.Fatal("underlying error was not preserved")
	}
}
