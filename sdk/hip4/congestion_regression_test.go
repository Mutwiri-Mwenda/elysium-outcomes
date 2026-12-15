package hip4

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCongestionBodyTimeoutAfterHeaders(t *testing.T) {
	var calls atomic.Int64
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.Copy(io.Discard, r.Body)
		w.Header().Add("Retry-After", "1")
		w.Header().Add("Retry-After", "5")
		w.Header().Set("X-Request-ID", "body-timeout")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, "private partial payload")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer server.Close()
	defer close(stop)
	client, err := newIsolatedFixtureClient(t, Config{
		Network: Mainnet, BaseURL: server.URL, Timeout: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	result, err := executeReadInfo[admittedTestResponse](context.Background(), client,
		OperationL2Book, admittedTestPayload(), false)
	requireMixed429(t, err, context.DeadlineExceeded)
	requireDuplicateRetryAfter(t, err, "5")
	var status *HTTPError
	if !errors.As(err, &status) || status.RequestID != "body-timeout" ||
		strings.Contains(err.Error(), "private partial payload") {
		t.Fatalf("unexpected timeout error: %v", err)
	}
	if result != nil || calls.Load() != 1 {
		t.Fatalf("result=%v HTTP calls=%d, want one failed attempt", result, calls.Load())
	}
	if got := requireAdmissionSnapshot(t, client.rateLimiter.controller); got.CooldownUntil.Before(start.Add(5 * time.Second)) {
		t.Fatalf("timeout lost cooldown feedback: %+v", got)
	}
	requireAdmittedClientClean(t, client)
}

func TestCongestionConcurrentFeedbackAcrossScopes(t *testing.T) {
	var calls atomic.Int64
	ready := make(chan struct{}, 2)
	finish := make(chan struct{})
	finished := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := calls.Add(1)
		if attempt > 2 {
			io.WriteString(w, `{"value":7}`)
			return
		}
		ready <- struct{}{}
		<-finish
		w.Header().Add("Retry-After", "1")
		if attempt == 1 {
			w.Header().Add("Retry-After", "5")
		} else {
			w.Header().Add("Retry-After", "9")
			w.Header().Set("Content-Length", "100")
		}
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, "private partial payload")
	}))
	defer server.Close()
	defer func() {
		if !finished {
			close(finish)
		}
	}()

	config := DefaultRateLimitConfig()
	config.MaxConcurrentAttempts = 2
	shared := newAdmittedTestClient(t, server, config, 1)
	second, err := NewClient(Config{
		Network: Mainnet, BaseURL: server.URL,
		RateLimiter: shared.RateLimiter(), RetryPolicy: &shared.retryPolicy,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer second.CloseIdleConnections()
	isolated := newAdmittedTestClient(t, server, config, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	results := make(chan error, 2)
	for _, client := range []*Client{shared, second} {
		go func() {
			_, err := executeReadInfo[admittedTestResponse](ctx, client, OperationL2Book, admittedTestPayload(), false)
			results <- err
		}()
	}
	for range 2 {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("both shared attempts did not reach the server")
		}
	}
	controller := shared.RateLimiter().controller
	if snapshot := requireAdmissionSnapshot(t, controller); snapshot.InFlight != 2 || !snapshot.CooldownUntil.IsZero() {
		t.Fatalf("unexpected state before feedback: %+v", snapshot)
	}
	observedAfter := time.Now()
	close(finish)
	finished = true
	incomplete := 0
	for range 2 {
		select {
		case err := <-results:
			var exhaustion *RetryError
			if !errors.Is(err, ErrRateLimited) || !errors.Is(err, ErrRetryAttemptsExhausted) ||
				!errors.As(err, &exhaustion) || exhaustion.Attempts != 1 ||
				strings.Contains(err.Error(), "private partial payload") {
				t.Fatalf("unexpected congestion failure: %v", err)
			}
			if errors.Is(err, io.ErrUnexpectedEOF) {
				incomplete++
				requireMixed429(t, err, io.ErrUnexpectedEOF)
			}
		case <-ctx.Done():
			t.Fatal("congestion responses did not complete")
		}
	}
	if snapshot := requireAdmissionSnapshot(t, controller); incomplete != 1 ||
		snapshot.CooldownUntil.Before(observedAfter.Add(9*time.Second)) {
		t.Fatalf("longest cooldown lost: incomplete=%d snapshot=%+v", incomplete, snapshot)
	}
	result, err := executeReadInfo[admittedTestResponse](ctx, isolated, OperationL2Book, admittedTestPayload(), false)
	if err != nil || result == nil || result.Value != 7 || calls.Load() != 3 {
		t.Fatalf("independent scope was affected: result=%v error=%v calls=%d", result, err, calls.Load())
	}
	requireAdmittedClientClean(t, shared)
	requireAdmittedClientClean(t, isolated)
}

func FuzzCongestionRetryAfterNormalization(f *testing.F) {
	for _, seed := range [][3]string{
		{"1", "20", "5"}, {"999999999999999999999999", "2", "1, 8"},
		{"Wed, 16 Dec 2026 12:00:10 GMT", "5", ""},
		{"invalid", "1, 3", "5, 7"}, {"1", "\u00a0", "\t"},
		{strings.Repeat("9", 4096), "2", ""},
	} {
		f.Add(seed[0], seed[1], seed[2])
	}
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, a, b, c string) {
		var want time.Duration
		var malformed, overflow bool
		for i, values := range [][]string{{a, b, c}, {a, c, b}, {b, a, c}, {b, c, a}, {c, a, b}, {c, b, a}} {
			httpErr := &HTTPError{StatusCode: http.StatusTooManyRequests, RetryAfter: values[0]}
			failure := withRetryAfterMetadata(httpErr, values, now)
			delay, invalid, err := retryAfterDelay(failure, httpErr, now)
			tooLong := errors.Is(err, ErrRetryAfterTooLong)
			if i == 0 {
				want, malformed, overflow = delay, invalid, tooLong
			} else if delay != want || invalid != malformed || tooLong != overflow {
				t.Fatal("header ordering changed normalization")
			}
			if later, _, laterErr := retryAfterDelay(failure, httpErr, now.Add(time.Second)); !tooLong &&
				(laterErr != nil || later != max(0, delay-time.Second)) {
				t.Fatal("delayed consumption changed the normalized deadline")
			}
		}
	})
}
