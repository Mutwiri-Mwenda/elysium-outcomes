package hip4

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type readTestResponse struct {
	Value int `json:"value"`
}

func newReadTestClient(
	t *testing.T,
	server *httptest.Server,
	maxAttempts int,
) *Client {
	t.Helper()

	policy := DefaultRetryPolicy()
	policy.MaxAttempts = maxAttempts
	policy.InitialBackoff = 5 * time.Millisecond
	policy.MaxBackoff = 20 * time.Millisecond
	policy.JitterFraction = 0

	budget := RetryBudget{
		OperationTimeout: 5 * time.Second,
		MinAttemptBudget: 10 * time.Millisecond,
	}

	client, err := newIsolatedFixtureClient(t, Config{
		Network:     Mainnet,
		BaseURL:     server.URL,
		Timeout:     2 * time.Second,
		RetryPolicy: &policy,
		RetryBudget: &budget,
	})

	if err != nil {
		t.Fatal(err)
	}

	return client
}

func TestExecuteReadInfoSuccess(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

			if r.Method != http.MethodPost {
				t.Error("unexpected HTTP method")
			}

			if r.URL.Path != "/info" {
				t.Error("unexpected request path")
			}

			var payload map[string]string

			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if payload["type"] != "outcomeMeta" {
				t.Error("unexpected request payload")
			}

			w.Header().Set("Content-Type", "application/json")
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
		t.Fatalf("unexpected result: %+v", result)
	}

	if calls.Load() != 1 {
		t.Fatal("successful request was retried")
	}
}

func TestExecuteReadInfoTransientRecovery(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempt := calls.Add(1)

			if attempt < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, `{"error":"temporary failure"}`)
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

	if calls.Load() != 3 {
		t.Fatalf("calls=%d, want 3", calls.Load())
	}
}

func TestExecuteReadInfoAttemptsExhausted(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempt := calls.Add(1)

			w.Header().Set(
				"X-Request-ID",
				fmt.Sprintf("attempt-%d", attempt),
			)

			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"error":"unavailable"}`)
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

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	var retryErr *RetryError

	if !errors.As(err, &retryErr) {
		t.Fatal("expected RetryError")
	}

	if retryErr.Attempts != 3 || calls.Load() != 3 {
		t.Fatal("incorrect attempt count")
	}

	var httpErr *HTTPError

	if !errors.As(err, &httpErr) {
		t.Fatal("HTTP error was lost")
	}

	if httpErr.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("HTTP status was lost")
	}

	if httpErr.RequestID != "attempt-3" {
		t.Fatal("most recent request ID was lost")
	}

	if httpErr.Operation != "outcomeMeta" {
		t.Fatal("operation name was lost")
	}
}

func TestExecuteReadInfoPermanentHTTPFailures(t *testing.T) {
	statuses := []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusUnprocessableEntity,
		http.StatusNotImplemented,
	}

	for _, status := range statuses {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32

			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					w.WriteHeader(status)
					fmt.Fprint(w, `{"error":"permanent failure"}`)
				}),
			)
			defer server.Close()

			client := newReadTestClient(t, server, 3)

			_, err := executeReadInfo[readTestResponse](
				context.Background(),
				client,
				"outcomeMeta",
				map[string]string{"type": "outcomeMeta"},
				false,
			)

			var httpErr *HTTPError

			if !errors.As(err, &httpErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			if httpErr.StatusCode != status {
				t.Fatal("incorrect HTTP status")
			}

			if calls.Load() != 1 {
				t.Fatal("permanent HTTP failure was retried")
			}
		})
	}
}

func TestExecuteReadInfoRetriesDisabled(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 1)

	_, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 1 {
		t.Fatal("disabled retries dispatched another request")
	}
}

func TestExecuteReadInfoRateLimitRecovery(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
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
		t.Fatal("rate-limited operation did not recover")
	}

	if calls.Load() != 2 {
		t.Fatal("unexpected request count")
	}
}

func TestExecuteReadInfoExcessiveRetryAfter(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "30")
			w.Header().Set("X-Request-ID", "rate-limit-test")
			w.WriteHeader(http.StatusTooManyRequests)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	_, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if !errors.Is(err, ErrRetryAfterTooLong) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, ErrRateLimited) {
		t.Fatal("rate limit error was lost")
	}

	if calls.Load() != 1 {
		t.Fatal("excessive server delay was ignored")
	}

	var httpErr *HTTPError

	if !errors.As(err, &httpErr) {
		t.Fatal("HTTP error was lost")
	}

	if httpErr.RetryAfter != "30" {
		t.Fatal("Retry-After header was lost")
	}
}

func TestRetryFixtureMalformedRetryAfter(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "invalid")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}

			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeRetryFixture[readTestResponse](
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
		t.Fatal("malformed header fallback failed")
	}

	if calls.Load() != 2 {
		t.Fatal("unexpected request count")
	}
}

func TestExecuteReadInfoInvalidResponses(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "malformed JSON",
			body: `{"value":`,
		},
		{
			name: "unexpected null",
			body: `null`,
		},
		{
			name: "wrong response type",
			body: `{"value":"invalid"}`,
		},
		{
			name: "HTML response",
			body: `<html>error</html>`,
		},
		{
			name: "empty response",
			body: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32

			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					fmt.Fprint(w, tt.body)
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
				t.Fatal("invalid response returned a result")
			}

			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("unexpected error: %v", err)
			}

			if calls.Load() != 1 {
				t.Fatal("invalid response was retried")
			}
		})
	}
}

func TestExecuteReadInfoNullableSuccess(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			fmt.Fprint(w, `null`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"settledOutcome",
		map[string]any{
			"type":    "settledOutcome",
			"outcome": 17209,
		},
		true,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result != nil {
		t.Fatal("expected nullable success")
	}

	if calls.Load() != 1 {
		t.Fatal("nullable success was retried")
	}
}

func TestExecuteReadInfoNullHTTPFailure(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
			}

			fmt.Fprint(w, `null`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	result, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"settledOutcome",
		map[string]any{
			"type":    "settledOutcome",
			"outcome": 17209,
		},
		true,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result != nil {
		t.Fatal("expected nullable success")
	}

	if calls.Load() != 2 {
		t.Fatal("HTTP failure was mistaken for nullable success")
	}
}

func TestExecuteReadInfoResponseTooLarge(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			fmt.Fprint(w, `{"value":123456789}`)
		}),
	)
	defer server.Close()

	client, err := newIsolatedFixtureClient(t, Config{
		Network:         Mainnet,
		BaseURL:         server.URL,
		MaxResponseSize: 8,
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

	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 1 {
		t.Fatal("oversized response was retried")
	}
}

func TestExecuteReadInfoInvalidPayload(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	_, err := executeReadInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		make(chan int),
		false,
	)

	var transportErr *TransportError

	if !errors.As(err, &transportErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	if transportErr.Kind != TransportErrorRequest {
		t.Fatal("incorrect error classification")
	}

	var jsonErr *json.UnsupportedTypeError

	if !errors.As(err, &jsonErr) {
		t.Fatal("original JSON error was lost")
	}

	if calls.Load() != 0 {
		t.Fatal("invalid payload reached the server")
	}
}

func TestExecuteReadInfoCancelledContext(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := executeReadInfo[readTestResponse](
		ctx,
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 0 {
		t.Fatal("cancelled request reached the server")
	}
}

func TestExecuteReadInfoOperationTimeout(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

			_, _ = io.Copy(io.Discard, r.Body)

			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}),
	)
	defer server.Close()

	budget := RetryBudget{
		OperationTimeout: 200 * time.Millisecond,
		MinAttemptBudget: 10 * time.Millisecond,
	}

	client, err := newIsolatedFixtureClient(t, Config{
		Network:     Mainnet,
		BaseURL:     server.URL,
		Timeout:     3 * time.Second,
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

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() > 1 {
		t.Fatal("expired operation dispatched another request")
	}
}

func TestExecuteReadInfoInvalidClient(t *testing.T) {
	for _, client := range []*Client{nil, &Client{}} {
		result, err := executeReadInfo[readTestResponse](
			context.Background(),
			client,
			"outcomeMeta",
			map[string]string{"type": "outcomeMeta"},
			false,
		)

		if err == nil || result != nil {
			t.Fatal("uninitialized client was accepted")
		}
	}
}

func TestExecuteReadInfoInvalidArguments(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	tests := []struct {
		name      string
		ctx       context.Context
		operation string
	}{
		{
			name:      "nil context",
			ctx:       nil,
			operation: "outcomeMeta",
		},
		{
			name:      "empty operation",
			ctx:       context.Background(),
			operation: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := executeReadInfo[readTestResponse](
				tt.ctx,
				client,
				tt.operation,
				map[string]string{"type": "outcomeMeta"},
				false,
			)

			if err == nil {
				t.Fatal("invalid argument was accepted")
			}
		})
	}

	if calls.Load() != 0 {
		t.Fatal("invalid arguments reached the server")
	}
}

type changingReadPayload struct {
	calls atomic.Int32
}

func (p *changingReadPayload) MarshalJSON() ([]byte, error) {
	value := p.calls.Add(1)

	return json.Marshal(struct {
		Type  string `json:"type"`
		Value int32  `json:"value"`
	}{
		Type:  "outcomeMeta",
		Value: value,
	})
}

func TestExecuteReadInfoPayloadSnapshot(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex

	var bodies [][]byte

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)

			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			mu.Lock()
			bodies = append(bodies, body)
			mu.Unlock()

			if calls.Add(1) < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			fmt.Fprint(w, `{"value":42}`)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)
	payload := &changingReadPayload{}

	result, err := executeReadInfo[readTestResponse](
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
		t.Fatal("operation did not recover")
	}

	if payload.calls.Load() != 1 {
		t.Fatal("original payload was serialized more than once")
	}

	mu.Lock()
	defer mu.Unlock()

	if len(bodies) != 3 {
		t.Fatalf("received %d request bodies", len(bodies))
	}

	for i := 1; i < len(bodies); i++ {
		if !bytes.Equal(bodies[0], bodies[i]) {
			t.Fatal("retry request payload changed")
		}
	}
}

func TestExecuteReadInfoSingleAttemptIsolation(t *testing.T) {
	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	_, err := executeInfo[readTestResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	var httpErr *HTTPError

	if !errors.As(err, &httpErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	var retryErr *RetryError

	if errors.As(err, &retryErr) {
		t.Fatal("single-attempt operation entered retry engine")
	}

	if calls.Load() != 1 {
		t.Fatal("single-attempt operation was retried")
	}
}

func TestRetryFixtureConcurrentIsolation(t *testing.T) {
	const workers = 50

	var calls atomic.Int32
	var mu sync.Mutex

	attempts := make(map[int]int)

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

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

			if attempt < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			_ = json.NewEncoder(w).Encode(readTestResponse{
				Value: payload.ID,
			})
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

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

			if err != nil {
				results <- err
				return
			}

			if result == nil || result.Value != id {
				results <- fmt.Errorf(
					"worker %d received incorrect response",
					id,
				)
				return
			}

			results <- nil
		}(i)
	}

	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}

	if calls.Load() != workers*3 {
		t.Fatalf(
			"requests=%d, want %d",
			calls.Load(),
			workers*3,
		)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(attempts) != workers {
		t.Fatal("logical operation count mismatch")
	}

	for id, count := range attempts {
		if count != 3 {
			t.Errorf(
				"worker %d attempts=%d, want 3",
				id,
				count,
			)
		}
	}
}

func TestAdmittedAttemptConcurrentIsolation(t *testing.T) {
	const workers = 6

	var calls atomic.Int32
	var mu sync.Mutex

	attempts := make(map[int]int)

	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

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

			if attempt < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}

			_ = json.NewEncoder(w).Encode(readTestResponse{
				Value: payload.ID,
			})
		}),
	)
	defer server.Close()

	client := newReadTestClient(t, server, 3)

	results := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(id int) {
			defer wg.Done()

			result, err := executeReadInfo[readTestResponse](
				context.Background(),
				client,
				OperationL2Book,
				map[string]any{
					"type": OperationL2Book,
					"id":   id,
					"coin": "#14911",
				},
				false,
			)

			if err != nil {
				results <- err
				return
			}

			if result == nil || result.Value != id {
				results <- fmt.Errorf(
					"worker %d received incorrect response",
					id,
				)
				return
			}

			results <- nil
		}(i)
	}

	wg.Wait()
	close(results)

	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}

	if calls.Load() != workers*3 {
		t.Fatalf(
			"requests=%d, want %d",
			calls.Load(),
			workers*3,
		)
	}

	requireAdmittedClientClean(t, client)

	mu.Lock()
	defer mu.Unlock()

	if len(attempts) != workers {
		t.Fatal("logical operation count mismatch")
	}

	for id, count := range attempts {
		if count != 3 {
			t.Errorf(
				"worker %d attempts=%d, want 3",
				id,
				count,
			)
		}
	}
}
