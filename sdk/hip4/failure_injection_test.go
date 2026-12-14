package hip4

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestFailureInjectionConnectionRefused(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	address := listener.Addr().String()

	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 3
	policy.InitialBackoff = time.Millisecond
	policy.MaxBackoff = 10 * time.Millisecond
	policy.JitterFraction = 0

	client, err := newIsolatedFixtureClient(t, Config{
		Network:     Mainnet,
		BaseURL:     "http://" + address,
		Timeout:     time.Second,
		RetryPolicy: &policy,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if result != nil {
		t.Fatal("failed operation returned a result")
	}

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("connection refusal was lost: %v", err)
	}

	var retryErr *RetryError
	if !errors.As(err, &retryErr) {
		t.Fatal("expected RetryError")
	}

	if retryErr.Attempts != 3 {
		t.Fatalf("attempts=%d, want 3", retryErr.Attempts)
	}

	var transportErr *TransportError
	if !errors.As(err, &transportErr) {
		t.Fatal("transport error was lost")
	}

	if transportErr.Kind != TransportErrorNetwork {
		t.Fatal("incorrect transport error classification")
	}
}

func TestFailureInjectionConnectionReset(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)

			if calls.Add(1) == 1 {
				hijacker, ok := w.(http.Hijacker)
				if !ok {
					t.Error("HTTP hijacking unavailable")
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

				conn, _, err := hijacker.Hijack()
				if err != nil {
					t.Error(err)
					return
				}

				tcpConn, ok := conn.(*net.TCPConn)
				if !ok {
					t.Error("expected TCP connection")
					_ = conn.Close()
					return
				}

				if err := tcpConn.SetLinger(0); err != nil {
					t.Error(err)
				}

				_ = tcpConn.Close()
				return
			}

			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("operation did not recover")
	}

	if calls.Load() != 2 {
		t.Fatalf("requests=%d, want 2", calls.Load())
	}
}

func TestFailureInjectionInterruptedResponse(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Content-Length", "100")
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, `{"value":`)
				return
			}

			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("operation did not recover")
	}

	if calls.Load() != 2 {
		t.Fatalf("requests=%d, want 2", calls.Load())
	}
}

func TestFailureInjectionRepeatedInterruptedResponses(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{"value":`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if result != nil {
		t.Fatal("partial response escaped")
	}

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("underlying response error was lost")
	}

	var transportErr *TransportError
	if !errors.As(err, &transportErr) {
		t.Fatal("expected TransportError")
	}

	if transportErr.Kind != TransportErrorResponse {
		t.Fatal("incorrect transport error classification")
	}

	if calls.Load() != 3 {
		t.Fatalf("requests=%d, want 3", calls.Load())
	}
}

func TestFailureInjectionMixedTransientFailures(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch calls.Add(1) {
			case 1:
				w.WriteHeader(http.StatusServiceUnavailable)

			case 2:
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)

			default:
				fmt.Fprint(w, `{"value":42}`)
			}
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("mixed transient failures did not recover")
	}

	if calls.Load() != 3 {
		t.Fatalf("requests=%d, want 3", calls.Load())
	}
}

func TestFailureInjectionPermanentFailureAfterRetry(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			w.Header().Set("X-Request-ID", "permanent-failure")
			w.WriteHeader(http.StatusUnauthorized)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if result != nil {
		t.Fatal("failed operation returned a result")
	}

	if !errors.Is(err, ErrNotRetryable) {
		t.Fatalf("unexpected error: %v", err)
	}

	var retryErr *RetryError
	if !errors.As(err, &retryErr) {
		t.Fatal("expected RetryError")
	}

	if retryErr.Attempts != 2 {
		t.Fatal("incorrect attempt count")
	}

	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatal("HTTP error was lost")
	}

	if httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatal("last HTTP failure was lost")
	}

	if httpErr.RequestID != "permanent-failure" {
		t.Fatal("request ID was lost")
	}

	if calls.Load() != 2 {
		t.Fatal("permanent failure triggered another request")
	}
}

func TestFailureInjectionPositiveRetryAfter(t *testing.T) {
	var calls atomic.Int32
	requestTimes := make(chan time.Time, 2)

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempt := calls.Add(1)

			if attempt <= 2 {
				requestTimes <- time.Now()
			}

			if attempt == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}

			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	policy := DefaultRetryPolicy()
	policy.InitialBackoff = 10 * time.Millisecond
	policy.MaxBackoff = 2 * time.Second
	policy.JitterFraction = 0

	budget := RetryBudget{
		OperationTimeout: 5 * time.Second,
		MinAttemptBudget: 100 * time.Millisecond,
	}

	client, err := newIsolatedFixtureClient(t, Config{
		Network:     Mainnet,
		BaseURL:     server.URL,
		RetryPolicy: &policy,
		RetryBudget: &budget,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("rate-limited operation did not recover")
	}

	if calls.Load() != 2 {
		t.Fatal("unexpected request count")
	}

	first := <-requestTimes
	second := <-requestTimes

	if elapsed := second.Sub(first); elapsed < time.Second {
		t.Fatalf("Retry-After violated: %s", elapsed)
	}
}

func TestFailureInjectionNetworkErrorClassification(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "connection reset",
			err:  syscall.ECONNRESET,
			want: true,
		},
		{
			name: "connection refused",
			err:  syscall.ECONNREFUSED,
			want: true,
		},
		{
			name: "broken pipe",
			err:  syscall.EPIPE,
			want: true,
		},
		{
			name: "socket timeout",
			err:  syscall.ETIMEDOUT,
			want: true,
		},
		{
			name: "temporary DNS failure",
			err: &net.DNSError{
				IsTemporary: true,
			},
			want: true,
		},
		{
			name: "DNS timeout",
			err: &net.DNSError{
				IsTimeout: true,
			},
			want: true,
		},
		{
			name: "permanent DNS failure",
			err: &net.DNSError{
				IsNotFound: true,
			},
			want: false,
		},
		{
			name: "unknown error",
			err:  errors.New("unknown network failure"),
			want: false,
		},
		{
			name: "cancelled context",
			err:  context.Canceled,
			want: false,
		},
		{
			name: "expired context",
			err:  context.DeadlineExceeded,
			want: false,
		},
		{
			name: "wrapped cancellation",
			err: fmt.Errorf(
				"network operation: %w",
				context.Canceled,
			),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRetryableNetworkError(tt.err); got != tt.want {
				t.Fatalf("retryable=%v, want %v", got, tt.want)
			}
		})
	}
}
