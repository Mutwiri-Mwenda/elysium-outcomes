package hip4

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestOutageNetworkDiagnostics(t *testing.T) {
	const workers = 100
	const maxAttempts = 3

	var requests atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, maxAttempts)

	start := make(chan struct{})
	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			<-start

			started := time.Now()

			result, err := executeRetryFixture[readTestResponse](
				context.Background(),
				client,
				"outcomeMeta",
				map[string]any{
					"type": "outcomeMeta",
					"id":   id,
				},
				false,
			)

			elapsed := time.Since(started)

			if result != nil {
				results <- fmt.Errorf(
					"worker=%d unexpected result",
					id,
				)
				return
			}

			if errors.Is(err, ErrRetryAttemptsExhausted) {
				var retryErr *RetryError
				var httpErr *HTTPError

				if errors.As(err, &retryErr) &&
					retryErr.Attempts == maxAttempts &&
					errors.As(err, &httpErr) &&
					httpErr.StatusCode == http.StatusServiceUnavailable {
					results <- nil
					return
				}
			}

			var transportErr *TransportError

			if errors.As(err, &transportErr) {
				results <- fmt.Errorf(
					"worker=%d elapsed=%s kind=%s stage=%s cause_type=%T cause=%+v retryable=%v error=%v",
					id,
					elapsed,
					transportErr.Kind,
					transportErr.Stage,
					transportErr.Cause,
					transportErr.Cause,
					isRetryable(err),
					err,
				)
				return
			}

			var retryErr *RetryError

			if errors.As(err, &retryErr) {
				results <- fmt.Errorf(
					"worker=%d elapsed=%s attempts=%d reason=%v last_error=%v",
					id,
					elapsed,
					retryErr.Attempts,
					retryErr.Reason,
					retryErr.LastError,
				)
				return
			}

			results <- fmt.Errorf(
				"worker=%d elapsed=%s error_type=%T error=%+v",
				id,
				elapsed,
				err,
				err,
			)
		}(i)
	}

	close(start)

	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}

	expected := int32(workers * maxAttempts)

	if requests.Load() != expected {
		t.Errorf(
			"requests=%d expected=%d",
			requests.Load(),
			expected,
		)
	}
}
