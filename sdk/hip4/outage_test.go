package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestOutageConcurrentAttemptLimits(t *testing.T) {
	const workers = 100
	const maximumAttempts = 3

	var requests atomic.Int32

	var mu sync.Mutex
	attempts := make(map[int]int)

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)

			var payload struct {
				ID int `json:"id"`
			}

			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			mu.Lock()
			attempts[payload.ID]++
			attempt := attempts[payload.ID]
			mu.Unlock()

			w.Header().Set(
				"X-Request-ID",
				fmt.Sprintf("worker-%d-attempt-%d", payload.ID, attempt),
			)

			w.WriteHeader(http.StatusServiceUnavailable)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, maximumAttempts)

	start := make(chan struct{})
	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			<-start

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

			if result != nil {
				results <- fmt.Errorf(
					"worker %d returned unexpected result",
					id,
				)
				return
			}

			if !errors.Is(err, ErrRetryAttemptsExhausted) {
				results <- fmt.Errorf(
					"worker %d unexpected error: %v",
					id,
					err,
				)
				return
			}

			var retryErr *RetryError
			if !errors.As(err, &retryErr) {
				results <- fmt.Errorf(
					"worker %d missing RetryError",
					id,
				)
				return
			}

			if retryErr.Attempts != maximumAttempts {
				results <- fmt.Errorf(
					"worker %d incorrect attempt count",
					id,
				)
				return
			}

			var httpErr *HTTPError
			if !errors.As(err, &httpErr) {
				results <- fmt.Errorf(
					"worker %d missing HTTPError",
					id,
				)
				return
			}

			expectedID := fmt.Sprintf(
				"worker-%d-attempt-%d",
				id,
				maximumAttempts,
			)

			if httpErr.RequestID != expectedID {
				results <- fmt.Errorf(
					"worker %d received another operation's error",
					id,
				)
				return
			}

			results <- nil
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

	expectedRequests := int32(workers * maximumAttempts)

	if requests.Load() != expectedRequests {
		t.Fatalf(
			"requests=%d, want %d",
			requests.Load(),
			expectedRequests,
		)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(attempts) != workers {
		t.Fatalf(
			"operations=%d, want %d",
			len(attempts),
			workers,
		)
	}

	for id, count := range attempts {
		if count != maximumAttempts {
			t.Errorf(
				"worker %d attempts=%d, want %d",
				id,
				count,
				maximumAttempts,
			)
		}
	}
}

func TestOutageClientRecovery(t *testing.T) {
	var unavailable atomic.Bool
	var requests atomic.Int32

	unavailable.Store(true)

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)

			if unavailable.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	payload := map[string]string{
		"type": "outcomeMeta",
	}

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		payload,
		false,
	)

	if result != nil {
		t.Fatal("outage returned a result")
	}

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatalf("unexpected outage error: %v", err)
	}

	if requests.Load() != 3 {
		t.Fatal("incorrect outage attempt count")
	}

	unavailable.Store(false)

	result, err = executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		payload,
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("client did not recover after upstream recovery")
	}

	if requests.Load() != 4 {
		t.Fatal("recovered operation was unnecessarily retried")
	}
}
