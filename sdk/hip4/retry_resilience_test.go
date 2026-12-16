package hip4

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestResilienceCancellationDuringHTTPRequest(t *testing.T) {
	var calls atomic.Int32

	started := make(chan struct{})
	finished := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempt := calls.Add(1)

			_, _ = io.Copy(io.Discard, r.Body)

			if attempt == 1 {
				close(started)
				defer close(finished)
			}

			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	resultCh := make(chan error, 1)

	go func() {
		_, err := executeReadInfo[readTestResponse](
			ctx,
			client,
			"outcomeMeta",
			map[string]string{"type": "outcomeMeta"},
			false,
		)

		resultCh <- err
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP request did not start")
	}

	cancel()

	select {
	case err := <-resultCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("cancelled operation did not terminate")
	}

	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not observe cancellation")
	}

	if calls.Load() != 1 {
		t.Fatal("cancelled operation dispatched another request")
	}
}

func TestResilienceCancellationDuringHTTPBackoff(t *testing.T) {
	var calls atomic.Int32

	responseSent := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempt := calls.Add(1)

			w.WriteHeader(http.StatusServiceUnavailable)

			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}

			if attempt == 1 {
				close(responseSent)
			}
		}),
	)
	defer server.Close()

	policy := DefaultRetryPolicy()
	policy.InitialBackoff = 2 * time.Second
	policy.MaxBackoff = 3 * time.Second
	policy.JitterFraction = 0

	budget := RetryBudget{
		OperationTimeout: 10 * time.Second,
		MinAttemptBudget: 100 * time.Millisecond,
	}

	limiterConfig := DefaultRateLimitConfig()
	limiterConfig.MaxConcurrentAttempts = 1
	limiter, err := NewRateLimiter(limiterConfig)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(Config{
		Network:     Mainnet,
		BaseURL:     server.URL,
		RetryPolicy: &policy,
		RetryBudget: &budget,
		RateLimiter: limiter,
	})
	if err != nil {
		t.Fatal(err)
	}

	defer client.CloseIdleConnections()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	resultCh := make(chan error, 1)

	go func() {
		_, err := executeReadInfo[readTestResponse](
			ctx,
			client,
			"outcomeMeta",
			map[string]string{"type": "outcomeMeta"},
			false,
		)

		resultCh <- err
	}()

	select {
	case <-responseSent:
	case <-time.After(3 * time.Second):
		t.Fatal("initial response was not sent")
	}

	// An independent caller must be able to take the only permit while
	// the first operation is still pending its retry.
	probe, cancelProbe := context.WithTimeout(context.Background(), time.Second)
	defer cancelProbe()
	release, err := limiter.controller.Acquire(probe, 2)
	if err != nil {
		t.Fatalf("permit unavailable during retry backoff: %v", err)
	}
	defer release()
	select {
	case err := <-resultCh:
		t.Fatalf("operation finished before cancellation: %v", err)
	default:
	}

	cancel()

	select {
	case err := <-resultCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("cancelled operation did not terminate")
	}

	release()
	requireAdmittedClientClean(t, client)

	if calls.Load() != 1 {
		t.Fatal("cancellation permitted another HTTP request")
	}
}

func TestResilienceInsufficientHTTPRetryBudget(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		}),
	)
	defer server.Close()

	policy := DefaultRetryPolicy()
	policy.MaxBackoff = 2 * time.Second

	budget := RetryBudget{
		OperationTimeout: 500 * time.Millisecond,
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

	_, err = executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if !errors.Is(err, ErrRetryBudgetExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, ErrRateLimited) {
		t.Fatal("underlying rate-limit failure was lost")
	}

	if calls.Load() != 1 {
		t.Fatal("operation exceeded its retry budget")
	}
}

func TestResilienceParentDeadline(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}),
	)
	defer server.Close()

	policy := DefaultRetryPolicy()
	policy.InitialBackoff = time.Second
	policy.MaxBackoff = 2 * time.Second
	policy.JitterFraction = 0

	client, err := newIsolatedFixtureClient(t, Config{
		Network:     Mainnet,
		BaseURL:     server.URL,
		RetryPolicy: &policy,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		500*time.Millisecond,
	)
	defer cancel()

	_, err = executeReadInfo[readTestResponse](
		ctx,
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if !errors.Is(err, ErrRetryBudgetExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 1 {
		t.Fatal("parent deadline was not respected")
	}
}

func TestResilienceCancellationPreservesLastFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		policy := executorTestPolicy()
		budget := DefaultRetryBudget()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		upstream := &HTTPError{
			StatusCode: http.StatusServiceUnavailable,
			Operation:  "outcomeMeta",
			RequestID:  "failure-before-cancellation",
		}

		calls := 0

		go func() {
			time.Sleep(50 * time.Millisecond)
			cancel()
		}()

		result, err := executeWithRetry(
			ctx,
			policy,
			budget,
			func(context.Context) (int, error) {
				calls++
				return 99, upstream
			},
		)

		if result != 0 {
			t.Fatal("partial result escaped")
		}

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

		if !errors.Is(err, upstream) {
			t.Fatal("last upstream failure was lost")
		}

		var retryErr *RetryError
		if !errors.As(err, &retryErr) {
			t.Fatal("expected RetryError")
		}

		if retryErr.Attempts != 1 || calls != 1 {
			t.Fatal("cancellation violated attempt invariant")
		}
	})
}

func TestResilienceOperationDeadlineDuringLaterAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		policy := executorTestPolicy()

		budget := RetryBudget{
			OperationTimeout: 500 * time.Millisecond,
			MinAttemptBudget: 100 * time.Millisecond,
		}

		calls := 0

		result, err := executeWithRetry(
			context.Background(),
			policy,
			budget,
			func(ctx context.Context) (int, error) {
				calls++

				if calls == 1 {
					return 0, &HTTPError{
						StatusCode: http.StatusServiceUnavailable,
						Operation:  "outcomeMeta",
					}
				}

				<-ctx.Done()

				return 99, ctx.Err()
			},
		)

		if result != 0 {
			t.Fatal("expired operation returned partial result")
		}

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}

		var retryErr *RetryError
		if !errors.As(err, &retryErr) {
			t.Fatal("expected RetryError")
		}

		if retryErr.Attempts != 2 || calls != 2 {
			t.Fatal("incorrect attempt count")
		}
	})
}

func TestResilienceAttemptBudgetInvariant(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for maximum := 1; maximum <= 10; maximum++ {
			for _, timeout := range []time.Duration{
				5 * time.Millisecond,
				10 * time.Millisecond,
				20 * time.Millisecond,
				50 * time.Millisecond,
			} {
				policy := DefaultRetryPolicy()
				policy.MaxAttempts = maximum
				policy.InitialBackoff = time.Millisecond
				policy.MaxBackoff = 10 * time.Millisecond
				policy.JitterFraction = 0

				budget := RetryBudget{
					OperationTimeout: timeout,
					MinAttemptBudget: time.Millisecond,
				}

				calls := 0
				start := time.Now()

				result, err := executeWithRetry(
					context.Background(),
					policy,
					budget,
					func(ctx context.Context) (int, error) {
						calls++

						select {
						case <-ctx.Done():
							return 0, ctx.Err()

						case <-time.After(time.Millisecond):
							return 99, &HTTPError{
								StatusCode: http.StatusServiceUnavailable,
								Operation:  "outcomeMeta",
							}
						}
					},
				)

				if err == nil {
					t.Fatal("outage unexpectedly succeeded")
				}

				if result != 0 {
					t.Fatal("partial result escaped")
				}

				if calls < 1 || calls > maximum {
					t.Fatal(fmt.Sprintf(
						"calls=%d maximum=%d",
						calls,
						maximum,
					))
				}

				if elapsed := time.Since(start); elapsed > timeout {
					t.Fatalf(
						"operation exceeded deadline: %s > %s",
						elapsed,
						timeout,
					)
				}

				var retryErr *RetryError
				if !errors.As(err, &retryErr) {
					t.Fatal("expected RetryError")
				}

				if retryErr.Attempts != calls {
					t.Fatal("reported attempt count mismatch")
				}
			}
		}
	})
}
