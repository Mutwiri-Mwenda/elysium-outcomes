package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type admittedTestResponse struct {
	Value int `json:"value"`
}

func newAdmittedTestClient(
	t *testing.T,
	server *httptest.Server,
	config RateLimitConfig,
	maxAttempts int,
) *Client {
	t.Helper()

	limiter, err := NewRateLimiter(config)

	if err != nil {
		t.Fatal(err)
	}

	policy := DefaultRetryPolicy()
	policy.MaxAttempts = maxAttempts
	policy.InitialBackoff = 5 * time.Millisecond
	policy.MaxBackoff = 20 * time.Millisecond
	policy.JitterFraction = 0

	budget := DefaultRetryBudget()
	budget.OperationTimeout = 5 * time.Second
	budget.MinAttemptBudget = 10 * time.Millisecond

	client, err := NewClient(
		Config{
			Network:     Mainnet,
			BaseURL:     server.URL,
			Timeout:     2 * time.Second,
			RetryPolicy: &policy,
			RetryBudget: &budget,
			RateLimiter: limiter,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(client.CloseIdleConnections)

	return client
}

func admittedTestPayload() map[string]string {
	return map[string]string{
		"type": OperationL2Book,
		"coin": "#14911",
	}
}

func requireAdmittedClientClean(
	t *testing.T,
	client *Client,
) {
	t.Helper()

	requireLifecycleClean(
		t,
		client.rateLimiter.controller,
	)
}

func TestAdmittedAttemptSuccess(t *testing.T) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)

				if r.Method != http.MethodPost {
					t.Error("unexpected HTTP method")
				}

				if r.URL.Path != "/info" {
					t.Error("unexpected request path")
				}

				var payload map[string]string

				if err := json.NewDecoder(
					r.Body,
				).Decode(&payload); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}

				if payload["type"] != OperationL2Book {
					t.Error("incorrect request type")
				}

				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				io.WriteString(w, `{"value":42}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		admittedTestPayload(),
		false,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result == nil || result.Value != 42 {
		t.Fatal("incorrect response")
	}

	if calls.Load() != 1 {
		t.Fatal("unexpected attempt count")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptInvalidRequestNoHTTP(
	t *testing.T,
) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				io.WriteString(w, `{"value":42}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	tests := []struct {
		name      string
		operation string
		payload   any
		expected  error
	}{
		{
			name:      "mismatch",
			operation: OperationL2Book,
			payload: map[string]string{
				"type": OperationOutcomeMeta,
			},
			expected: ErrOperationMismatch,
		},
		{
			name:      "unknown endpoint",
			operation: "unknown",
			payload: map[string]string{
				"type": "unknown",
			},
			expected: ErrUnknownEndpointWeight,
		},
		{
			name:      "dynamic endpoint",
			operation: OperationRecentTrades,
			payload: map[string]string{
				"type": OperationRecentTrades,
			},
			expected: ErrDynamicEndpointWeight,
		},
		{
			name:      "duplicate type",
			operation: OperationL2Book,
			payload: json.RawMessage(
				`{"type":"l2Book","type":"outcomeMeta"}`,
			),
			expected: ErrDuplicateRequestField,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := executeReadInfo[admittedTestResponse](
				context.Background(),
				client,
				tt.operation,
				tt.payload,
				false,
			)

			if result != nil {
				t.Fatal("invalid request returned result")
			}

			if !errors.Is(err, tt.expected) {
				t.Fatalf(
					"error=%v want=%v",
					err,
					tt.expected,
				)
			}

			if calls.Load() != 0 {
				t.Fatal("invalid request reached HTTP server")
			}

			requireAdmittedClientClean(t, client)
		})
	}

	requireInvariantTokens(
		t,
		client.rateLimiter.controller,
		40,
	)
}

func TestAdmittedAttemptRetriesReusePayload(
	t *testing.T,
) {
	var calls atomic.Int64
	var mu sync.Mutex
	var bodies []string

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)

				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}

				mu.Lock()
				bodies = append(bodies, string(body))
				mu.Unlock()

				attempt := calls.Add(1)

				if attempt < 3 {
					w.WriteHeader(
						http.StatusServiceUnavailable,
					)

					io.WriteString(w, `{"error":"temporary"}`)
					return
				}

				io.WriteString(w, `{"value":42}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	payload := &countingRequestMarshaler{}

	result, err := executeReadInfo[admittedTestResponse](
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
		t.Fatal("incorrect retry result")
	}

	if calls.Load() != 3 {
		t.Fatalf(
			"attempts=%d want=3",
			calls.Load(),
		)
	}

	if payload.calls.Load() != 1 {
		t.Fatal("original payload serialized more than once")
	}

	mu.Lock()

	if len(bodies) != 3 {
		mu.Unlock()
		t.Fatal("incorrect captured request count")
	}

	for _, body := range bodies[1:] {
		if body != bodies[0] {
			mu.Unlock()
			t.Fatal("request payload changed across retries")
		}
	}

	mu.Unlock()

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptPermanentFailure(
	t *testing.T,
) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)

				w.WriteHeader(
					http.StatusBadRequest,
				)

				io.WriteString(w, `{"error":"invalid"}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		admittedTestPayload(),
		false,
	)

	if result != nil {
		t.Fatal("failed attempt returned result")
	}

	var httpError *HTTPError

	if !errors.As(err, &httpError) {
		t.Fatalf("unexpected error: %v", err)
	}

	if httpError.StatusCode != http.StatusBadRequest {
		t.Fatal("incorrect HTTP status")
	}

	if calls.Load() != 1 {
		t.Fatal("permanent failure was retried")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptExhaustion(t *testing.T) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)

				w.WriteHeader(
					http.StatusServiceUnavailable,
				)

				io.WriteString(w, `{"error":"unavailable"}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		admittedTestPayload(),
		false,
	)

	if result != nil {
		t.Fatal("exhausted operation returned result")
	}

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}

	var retryError *RetryError

	if !errors.As(err, &retryError) {
		t.Fatal("missing retry error")
	}

	if retryError.Attempts != 3 {
		t.Fatal("incorrect retry attempt count")
	}

	if calls.Load() != 3 {
		t.Fatal("incorrect HTTP attempt count")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptQueueRejectionNoHTTP(
	t *testing.T,
) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				io.WriteString(w, `{"value":42}`)
			},
		),
	)

	defer server.Close()

	config := DefaultRateLimitConfig()
	config.MaxConcurrentAttempts = 1
	config.MaxQueuedAttempts = 0

	client := newAdmittedTestClient(
		t,
		server,
		config,
		3,
	)

	release := acquireTestAdmission(
		t,
		client.rateLimiter.controller,
		2,
	)

	defer release()

	payload := &countingRequestMarshaler{}

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		payload,
		false,
	)

	if result != nil {
		t.Fatal("overloaded operation returned result")
	}

	if !errors.Is(err, ErrAdmissionQueueFull) {
		t.Fatalf("unexpected error: %v", err)
	}

	var retryError *RetryError

	if errors.As(err, &retryError) {
		t.Fatal("admission rejection triggered retries")
	}

	if calls.Load() != 0 {
		t.Fatal("rejected admission reached HTTP server")
	}

	snapshot := requireAdmissionSnapshot(
		t,
		client.rateLimiter.controller,
	)

	if snapshot.InFlight != 1 ||
		snapshot.Queued != 0 {
		t.Fatal("rejection modified active admission")
	}

	release()

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptFinal429Observed(
	t *testing.T,
) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)

				w.Header().Add("Retry-After", "1")
				w.Header().Add("Retry-After", "5")

				w.WriteHeader(
					http.StatusTooManyRequests,
				)

				io.WriteString(w, `{"error":"rate limited"}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		1,
	)

	start := time.Now()

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		admittedTestPayload(),
		false,
	)

	if result != nil {
		t.Fatal("rate-limited operation returned result")
	}

	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("unexpected error: %v", err)
	}

	requireDuplicateRetryAfter(t, err, "5")
	if calls.Load() != 1 {
		t.Fatal("unexpected HTTP attempt count")
	}

	snapshot := requireAdmissionSnapshot(
		t,
		client.rateLimiter.controller,
	)

	if snapshot.CooldownUntil.Before(
		start.Add(5 * time.Second),
	) {
		t.Fatal("final HTTP 429 did not activate cooldown")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptCancelledBeforeExecution(
	t *testing.T,
) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				io.WriteString(w, `{"value":42}`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	result, err := executeReadInfo[admittedTestResponse](
		ctx,
		client,
		OperationL2Book,
		admittedTestPayload(),
		false,
	)

	if result != nil {
		t.Fatal("cancelled operation returned result")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 0 {
		t.Fatal("cancelled operation reached HTTP server")
	}

	requireInvariantTokens(
		t,
		client.rateLimiter.controller,
		40,
	)

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptCancellationDuringHTTP(
	t *testing.T,
) {
	started := make(chan struct{})
	finished := make(chan struct{})
	stopHandler := make(chan struct{})

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					t.Errorf("read request body: %v", err)
					return
				}

				close(started)

				select {
				case <-r.Context().Done():
				case <-stopHandler:
				}

				close(finished)
			},
		),
	)

	defer server.Close()
	defer close(stopHandler)

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		1,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	resultChannel := make(chan error, 1)

	go func() {
		_, err := executeReadInfo[admittedTestResponse](
			ctx,
			client,
			OperationL2Book,
			admittedTestPayload(),
			false,
		)

		resultChannel <- err
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP attempt did not start")
	}

	snapshot := requireAdmissionSnapshot(
		t,
		client.rateLimiter.controller,
	)

	if snapshot.InFlight != 1 {
		t.Fatal("active HTTP attempt has no permit")
	}

	cancel()

	select {
	case err := <-resultChannel:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}

	case <-time.After(3 * time.Second):
		t.Fatal("cancelled operation did not return")
	}

	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("HTTP handler did not observe cancellation")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptDecodeFailure(t *testing.T) {
	var calls atomic.Int64

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				io.WriteString(w, `{"value":`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		3,
	)

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationL2Book,
		admittedTestPayload(),
		false,
	)

	if result != nil {
		t.Fatal("invalid response returned result")
	}

	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls.Load() != 1 {
		t.Fatal("invalid response triggered retries")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptNullableResponse(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `null`)
			},
		),
	)

	defer server.Close()

	client := newAdmittedTestClient(
		t,
		server,
		DefaultRateLimitConfig(),
		1,
	)

	result, err := executeReadInfo[admittedTestResponse](
		context.Background(),
		client,
		OperationSettledOutcome,
		map[string]any{
			"type":    OperationSettledOutcome,
			"outcome": 17209,
		},
		true,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result != nil {
		t.Fatal("nullable response returned non-nil result")
	}

	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptMalformedRetryAfterCooldown(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "invalid")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	config := DefaultRateLimitConfig()
	client := newAdmittedTestClient(t, server, config, 1)
	start := time.Now()
	_, err := executeReadInfo[admittedTestResponse](context.Background(), client, OperationL2Book, admittedTestPayload(), false)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("unexpected error: %v", err)
	}
	snapshot := requireAdmissionSnapshot(t, client.rateLimiter.controller)
	if snapshot.CooldownUntil.Before(start.Add(config.MaxSharedCooldown)) {
		t.Fatal("malformed Retry-After did not activate fallback cooldown")
	}
	if calls.Load() != 1 {
		t.Fatal("unexpected HTTP request count")
	}
	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptMixedResponse(t *testing.T) {
	for _, tt := range []struct {
		name       string
		status     int
		retryAfter string
		prior503   bool
		wantCalls  int64
		wantReason error
		blocked    bool
	}{
		{"final 429", 429, "5", true, 2, ErrRetryAttemptsExhausted, false},
		{"429 server hint exceeds backoff", 429, "5", false, 1, ErrRetryAfterTooLong, false},
		{"429 exceeds operation budget", 429, "8", false, 1, ErrRetryBudgetExhausted, false},
		{"429 observation fails", 429, "999999999999999999999", false, 1, ErrCooldownBlocked, true},
		{"404 EOF recovers", 404, "", false, 2, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				call := calls.Add(1)
				if tt.prior503 && call == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				if tt.wantReason == nil && call == 2 {
					io.WriteString(w, `{"value":7}`)
					return
				}
				w.Header().Set("Content-Length", "100")
				if tt.status == http.StatusTooManyRequests {
					w.Header().Add("Retry-After", "1")
					w.Header().Add("Retry-After", tt.retryAfter)
				}
				w.WriteHeader(tt.status)
				io.WriteString(w, "partial")
			}))
			defer server.Close()
			client := newAdmittedTestClient(t, server, DefaultRateLimitConfig(), 2)
			if tt.wantReason == ErrRetryBudgetExhausted {
				client.retryPolicy.MaxBackoff = 10 * time.Second
			}

			start := time.Now()
			result, err := executeReadInfo[admittedTestResponse](context.Background(),
				client, OperationL2Book, admittedTestPayload(), false)
			if calls.Load() != tt.wantCalls {
				t.Fatalf("HTTP calls = %d, want %d, error = %v", calls.Load(), tt.wantCalls, err)
			}
			requireAdmittedClientClean(t, client)
			snapshot := requireAdmissionSnapshot(t, client.rateLimiter.controller)
			if tt.wantReason == nil {
				if err != nil || result == nil || result.Value != 7 || !snapshot.CooldownUntil.IsZero() {
					t.Fatalf("unexpected recovery: result=%+v error=%v cooldown=%v", result, err, snapshot.CooldownUntil)
				}
				return
			}

			requireMixed429(t, err, io.ErrUnexpectedEOF)
			requireDuplicateRetryAfter(t, err, tt.retryAfter)
			if result != nil || !errors.Is(err, tt.wantReason) {
				t.Fatalf("result = %v, error = %v, want reason %v", result, err, tt.wantReason)
			}
			var retryErr *RetryError
			if tt.blocked {
				var observationErr *cooldownObservationError
				if errors.As(err, &retryErr) || !errors.As(err, &observationErr) || !snapshot.Blocked {
					t.Fatalf("expected terminal observation failure and blocked cooldown: %v", err)
				}
			} else if !errors.As(err, &retryErr) || retryErr.Attempts != int(tt.wantCalls) ||
				!errors.Is(retryErr.Reason, tt.wantReason) ||
				snapshot.CooldownUntil.Before(start.Add(5*time.Second)) {
				t.Fatalf("unexpected retry result or cooldown: error=%v snapshot=%+v", err, snapshot)
			}
			if tt.wantReason == ErrRetryBudgetExhausted && snapshot.CooldownUntil.Before(start.Add(8*time.Second)) {
				t.Fatalf("operation budget shortened shared cooldown: %+v", snapshot)
			}
		})
	}
}

func requireMixed429(t *testing.T, err, cause error) {
	t.Helper()
	var httpErr *HTTPError
	var transportErr *TransportError
	if !errors.Is(err, ErrRateLimited) || !errors.Is(err, cause) ||
		!errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusTooManyRequests ||
		httpErr.Body != nil || !errors.As(err, &transportErr) ||
		transportErr.Kind != TransportErrorResponse || !errors.Is(transportErr, cause) {
		t.Fatalf("mixed 429 error does not preserve HTTP and body failure: %v", err)
	}
}

func TestAdmittedAttemptMixed429Cancellation(t *testing.T) {
	bodyWritten := make(chan error, 1)
	stopHandler := make(chan struct{})
	var calls atomic.Int64
	// Bound the server send buffer and write beyond it before cancelling.
	// This gives the client time to enter body processing without a timer race.
	chunk := strings.Repeat("a", 64*1024)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) != 1 {
			t.Error("unexpected HTTP retry")
			return
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			bodyWritten <- err
			return
		}
		w.Header().Add("Retry-After", "1")
		w.Header().Add("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
		for range 64 {
			if _, err := io.WriteString(w, chunk); err != nil {
				bodyWritten <- err
				return
			}
		}
		w.(http.Flusher).Flush()
		bodyWritten <- nil
		select {
		case <-r.Context().Done():
		case <-stopHandler:
		}
	}))
	server.Config.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		if err := conn.(*net.TCPConn).SetWriteBuffer(4096); err != nil {
			t.Errorf("set server write buffer: %v", err)
		}
		return ctx
	}
	server.Start()
	defer server.Close()
	defer close(stopHandler)
	client := newAdmittedTestClient(t, server, DefaultRateLimitConfig(), 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := executeReadInfo[admittedTestResponse](ctx, client, OperationL2Book, admittedTestPayload(), false)
		runDone <- err
	}()
	select {
	case err := <-bodyWritten:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("response body did not reach the client")
	}
	cancel()
	select {
	case err := <-runDone:
		requireMixed429(t, err, context.Canceled)
		requireDuplicateRetryAfter(t, err, "5")
		var retryErr *RetryError
		if !errors.As(err, &retryErr) || retryErr.Attempts != 1 ||
			!errors.Is(retryErr.Reason, context.Canceled) {
			t.Fatalf("unexpected cancellation result: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled operation did not return")
	}
	if calls.Load() != 1 {
		t.Fatalf("HTTP attempts = %d, want 1", calls.Load())
	}
	if snapshot := requireAdmissionSnapshot(t, client.rateLimiter.controller); snapshot.CooldownUntil.Before(start.Add(5 * time.Second)) {
		t.Fatalf("cancelled 429 did not activate cooldown: %+v", snapshot)
	}
	requireAdmittedClientClean(t, client)
}

func TestAdmittedAttemptMixedOversizedResponse(t *testing.T) {
	const limit = 8
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Add("Retry-After", "1")
				w.Header().Add("Retry-After", "5")
				w.WriteHeader(status)
				io.WriteString(w, "oversized")
			}))
			defer server.Close()
			limiter, err := NewRateLimiter(DefaultRateLimitConfig())
			if err != nil {
				t.Fatal(err)
			}
			policy := DefaultRetryPolicy()
			policy.MaxAttempts = 2
			client, err := NewClient(Config{
				Network: Mainnet, BaseURL: server.URL, MaxResponseSize: limit,
				RateLimiter: limiter, RetryPolicy: &policy,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()

			start := time.Now()
			result, err := executeReadInfo[admittedTestResponse](context.Background(),
				client, OperationL2Book, admittedTestPayload(), false)
			if result != nil || calls.Load() != 1 || !errors.Is(err, ErrResponseTooLarge) {
				t.Fatalf("expected oversized failure after one HTTP call: result=%v calls=%d error=%v",
					result, calls.Load(), err)
			}
			requireDuplicateRetryAfter(t, err, "5")
			var httpErr *HTTPError
			var sizeErr *ResponseTooLargeError
			var retryErr *RetryError
			if !errors.As(err, &httpErr) || httpErr.StatusCode != status || httpErr.Body != nil ||
				!errors.As(err, &sizeErr) || sizeErr.Limit != limit || errors.As(err, &retryErr) {
				t.Fatalf("unexpected terminal error identities: %v", err)
			}
			snapshot := requireAdmissionSnapshot(t, limiter.controller)
			if status == http.StatusTooManyRequests {
				if !errors.Is(err, ErrRateLimited) || snapshot.CooldownUntil.Before(start.Add(5*time.Second)) {
					t.Fatalf("oversized 429 did not preserve congestion feedback: %v, %+v", err, snapshot)
				}
			} else if !snapshot.CooldownUntil.IsZero() {
				t.Fatalf("503 unexpectedly activated cooldown: %+v", snapshot)
			}
			requireAdmittedClientClean(t, client)
		})
	}
}

func requireDuplicateRetryAfter(t *testing.T, err error, second string) {
	t.Helper()
	var metadata *retryAfterMetadata
	if !errors.As(err, &metadata) || metadata.httpErr.RetryAfter != "1" ||
		len(metadata.values) != 2 || metadata.values[0] != "1" || metadata.values[1] != second {
		t.Fatalf("duplicate Retry-After metadata missing: %v", err)
	}
}
