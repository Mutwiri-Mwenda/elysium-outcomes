package hip4

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func deterministicBackoff(
	policy RetryPolicy,
	retryNumber int,
) (time.Duration, error) {
	return calculateBackoff(
		policy,
		retryNumber,
		0.5,
	)
}

func TestRetryScheduleHTTPHeaders(t *testing.T) {
	policy := DefaultRetryPolicy()

	now := time.Date(
		2026, time.December, 11,
		12, 0, 0, 0, time.UTC,
	)

	tests := []struct {
		name   string
		header string
		want   time.Duration
		err    error
	}{
		{
			name: "missing header",
			want: 200 * time.Millisecond,
		},
		{
			name:   "zero server delay",
			header: "0",
			want:   200 * time.Millisecond,
		},
		{
			name:   "server delay greater than local",
			header: "2",
			want:   2 * time.Second,
		},
		{
			name:   "server delay equals maximum",
			header: "5",
			want:   5 * time.Second,
		},
		{
			name:   "server delay exceeds maximum",
			header: "6",
			err:    ErrRetryAfterTooLong,
		},
		{
			name:   "large server delay",
			header: "30",
			err:    ErrRetryAfterTooLong,
		},
		{
			name:   "malformed header",
			header: "invalid",
			want:   200 * time.Millisecond,
		},
		{
			name:   "negative header",
			header: "-1",
			want:   200 * time.Millisecond,
		},
		{
			name:   "overflowing header",
			header: "18446744073709551616",
			err:    ErrRetryAfterTooLong,
		},
		{
			name: "future HTTP date",
			header: now.Add(3 * time.Second).
				Format(http.TimeFormat),
			want: 3 * time.Second,
		},
		{
			name: "past HTTP date",
			header: now.Add(-time.Minute).
				Format(http.TimeFormat),
			want: 200 * time.Millisecond,
		},
		{
			name: "HTTP date exceeds maximum",
			header: now.Add(time.Minute).
				Format(http.TimeFormat),
			err: ErrRetryAfterTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failure := &HTTPError{
				StatusCode: http.StatusTooManyRequests,
				Operation:  "outcomeMeta",
				RetryAfter: tt.header,
			}

			got, err := calculateRetrySchedule(
				policy,
				1,
				failure,
				now,
				deterministicBackoff,
			)

			if !errors.Is(err, tt.err) {
				t.Fatalf(
					"error = %v, want %v",
					err,
					tt.err,
				)
			}

			if got != tt.want {
				t.Fatalf(
					"delay = %s, want %s",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestRetryScheduleLocalDelayWins(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 5
	policy.InitialBackoff = time.Second

	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
		RetryAfter: "1",
	}

	got, err := calculateRetrySchedule(
		policy,
		3,
		failure,
		time.Now(),
		deterministicBackoff,
	)

	if err != nil {
		t.Fatal(err)
	}

	if got != 4*time.Second {
		t.Fatalf("unexpected delay: %s", got)
	}
}

func TestRetryScheduleNetworkFailure(t *testing.T) {
	failure := &TransportError{
		Kind:  TransportErrorResponse,
		Stage: "read response",
		Cause: io.ErrUnexpectedEOF,
	}

	got, err := calculateRetrySchedule(
		DefaultRetryPolicy(),
		2,
		failure,
		time.Now(),
		deterministicBackoff,
	)

	if err != nil {
		t.Fatal(err)
	}

	if got != 400*time.Millisecond {
		t.Fatalf("unexpected delay: %s", got)
	}
}

func TestRetrySchedulePermanentFailures(t *testing.T) {
	tests := []error{
		nil,
		context.Canceled,
		context.DeadlineExceeded,
		ErrResponseTooLarge,
		ErrInvalidResponse,
		&HTTPError{
			StatusCode: http.StatusBadRequest,
			RetryAfter: "2",
		},
		&HTTPError{
			StatusCode: http.StatusUnauthorized,
			RetryAfter: "2",
		},
		&HTTPError{
			StatusCode: http.StatusNotFound,
			RetryAfter: "2",
		},
		&HTTPError{
			StatusCode: http.StatusTemporaryRedirect,
			RetryAfter: "2",
		},
	}

	for _, failure := range tests {
		called := false

		calculator := func(
			RetryPolicy,
			int,
		) (time.Duration, error) {
			called = true
			return time.Second, nil
		}

		got, err := calculateRetrySchedule(
			DefaultRetryPolicy(),
			1,
			failure,
			time.Now(),
			calculator,
		)

		if !errors.Is(err, ErrNotRetryable) {
			t.Fatalf(
				"expected nonretryable error, got %v",
				err,
			)
		}

		if got != 0 {
			t.Fatal("permanent failure returned delay")
		}

		if called {
			t.Fatal(
				"backoff calculated for permanent failure",
			)
		}
	}
}

func TestRetryScheduleWrappedHTTPError(t *testing.T) {
	failure := fmt.Errorf(
		"SDK operation: %w",
		&HTTPError{
			StatusCode: http.StatusTooManyRequests,
			RetryAfter: "3",
		},
	)

	got, err := calculateRetrySchedule(
		DefaultRetryPolicy(),
		1,
		failure,
		time.Now(),
		deterministicBackoff,
	)

	if err != nil {
		t.Fatal(err)
	}

	if got != 3*time.Second {
		t.Fatalf("unexpected delay: %s", got)
	}
}

func TestRetryScheduleInvalidPolicy(t *testing.T) {
	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
	}

	got, err := calculateRetrySchedule(
		RetryPolicy{},
		1,
		failure,
		time.Now(),
		deterministicBackoff,
	)

	if err == nil || got != 0 {
		t.Fatal("invalid policy must be rejected")
	}
}

func TestRetryScheduleInvalidRetryNumber(t *testing.T) {
	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
	}

	for _, retry := range []int{-1, 0, 3, 100} {
		got, err := calculateRetrySchedule(
			DefaultRetryPolicy(),
			retry,
			failure,
			time.Now(),
			deterministicBackoff,
		)

		if err == nil || got != 0 {
			t.Fatalf(
				"invalid retry number accepted: %d",
				retry,
			)
		}
	}
}

func TestRetryScheduleDisabledRetries(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 1

	failure := &HTTPError{
		StatusCode: http.StatusTooManyRequests,
		RetryAfter: "1",
	}

	got, err := calculateRetrySchedule(
		policy,
		1,
		failure,
		time.Now(),
		deterministicBackoff,
	)

	if err == nil || got != 0 {
		t.Fatal("disabled retries must be respected")
	}
}

func TestRetryScheduleNilCalculator(t *testing.T) {
	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
	}

	got, err := calculateRetrySchedule(
		DefaultRetryPolicy(),
		1,
		failure,
		time.Now(),
		nil,
	)

	if err == nil || got != 0 {
		t.Fatal("nil calculator must be rejected")
	}
}

func TestRetryScheduleCalculatorFailure(t *testing.T) {
	expected := errors.New("calculator failure")

	calculator := func(
		RetryPolicy,
		int,
	) (time.Duration, error) {
		return 0, expected
	}

	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
	}

	got, err := calculateRetrySchedule(
		DefaultRetryPolicy(),
		1,
		failure,
		time.Now(),
		calculator,
	)

	if !errors.Is(err, expected) {
		t.Fatalf(
			"calculator error not preserved: %v",
			err,
		)
	}

	if got != 0 {
		t.Fatal("failed calculation returned delay")
	}
}

func TestRetryScheduleInvalidCalculatedDelay(t *testing.T) {
	policy := DefaultRetryPolicy()

	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
	}

	tests := []time.Duration{
		-time.Second,
		0,
		policy.MaxBackoff + time.Nanosecond,
	}

	for _, invalidDelay := range tests {
		calculator := func(
			RetryPolicy,
			int,
		) (time.Duration, error) {
			return invalidDelay, nil
		}

		got, err := calculateRetrySchedule(
			policy,
			1,
			failure,
			time.Now(),
			calculator,
		)

		if err == nil || got != 0 {
			t.Fatalf(
				"invalid delay accepted: %s",
				invalidDelay,
			)
		}
	}
}

func TestScheduleRetryRandomizedBounds(t *testing.T) {
	policy := DefaultRetryPolicy()

	failure := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
	}

	for i := 0; i < 1000; i++ {
		got, err := scheduleRetry(
			policy,
			1,
			failure,
			time.Now(),
		)

		if err != nil {
			t.Fatal(err)
		}

		if got < 160*time.Millisecond ||
			got > 240*time.Millisecond {
			t.Fatalf(
				"unexpected randomized delay: %s",
				got,
			)
		}
	}
}

func TestScheduleRetryServerDelayEnforced(t *testing.T) {
	policy := DefaultRetryPolicy()

	failure := &HTTPError{
		StatusCode: http.StatusTooManyRequests,
		RetryAfter: "3",
	}

	for i := 0; i < 100; i++ {
		got, err := scheduleRetry(
			policy,
			1,
			failure,
			time.Now(),
		)

		if err != nil {
			t.Fatal(err)
		}

		if got != 3*time.Second {
			t.Fatalf(
				"server delay not enforced: %s",
				got,
			)
		}
	}
}

func TestRetryScheduleTransportIntegration(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "3")
				w.Header().Set("X-Request-ID", "retry-test")

				w.WriteHeader(
					http.StatusTooManyRequests,
				)

				_, _ = w.Write(
					[]byte(`{"error":"rate limited"}`),
				)
			},
		),
	)
	defer server.Close()

	client, err := NewClient(Config{
		Network: Mainnet,
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, failure := executeInfo[struct{}](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{
			"type": "outcomeMeta",
		},
		false,
	)

	if result != nil {
		t.Fatal("expected nil result")
	}

	if !errors.Is(failure, ErrRateLimited) {
		t.Fatalf(
			"expected rate limit error, got %v",
			failure,
		)
	}

	var httpErr *HTTPError

	if !errors.As(failure, &httpErr) {
		t.Fatal("expected HTTPError")
	}

	if httpErr.RetryAfter != "3" {
		t.Fatal("Retry-After header was not preserved")
	}

	if httpErr.RequestID != "retry-test" {
		t.Fatal("request ID was not preserved")
	}

	delay, err := scheduleRetry(
		DefaultRetryPolicy(),
		1,
		failure,
		time.Now(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if delay != 3*time.Second {
		t.Fatalf(
			"unexpected scheduled delay: %s",
			delay,
		)
	}
}

func TestRetryScheduleInvariants(t *testing.T) {
	policy := DefaultRetryPolicy()
	policy.MaxAttempts = 10

	now := time.Now()

	for retry := 1; retry < policy.MaxAttempts; retry++ {
		for seconds := 0; seconds <= 10; seconds++ {
			failure := &HTTPError{
				StatusCode: http.StatusTooManyRequests,
				RetryAfter: fmt.Sprint(seconds),
			}

			delay, err := calculateRetrySchedule(
				policy,
				retry,
				failure,
				now,
				deterministicBackoff,
			)

			serverDelay := time.Duration(seconds) *
				time.Second

			if serverDelay > policy.MaxBackoff {
				if !errors.Is(
					err,
					ErrRetryAfterTooLong,
				) {
					t.Fatal(
						"excessive server delay accepted",
					)
				}

				if delay != 0 {
					t.Fatal(
						"rejected retry returned delay",
					)
				}

				continue
			}

			if err != nil {
				t.Fatal(err)
			}

			if delay <= 0 {
				t.Fatal("delay must be positive")
			}

			if delay > policy.MaxBackoff {
				t.Fatal("local maximum violated")
			}

			if delay < serverDelay {
				t.Fatal("server waiting period violated")
			}

			localDelay, err := deterministicBackoff(
				policy,
				retry,
			)
			if err != nil {
				t.Fatal(err)
			}

			if delay < localDelay {
				t.Fatal("local backoff violated")
			}
		}
	}
}

func TestRetryScheduleNormalizedDeadline(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	policy := DefaultRetryPolicy()
	policy.MaxBackoff = 10 * time.Second
	for _, tt := range []struct {
		name   string
		values []string
		want   time.Duration
		cause  error
	}{
		{"remaining", []string{"1", "8"}, 5 * time.Second, nil},
		{"valid despite malformed", []string{"invalid", "8"}, 5 * time.Second, nil},
		{"combined numeric", []string{"1, 8"}, 5 * time.Second, nil},
		{"combined malformed", []string{"1, invalid"}, 0, nil},
		{"all malformed", []string{"invalid", ""}, 0, nil},
		{"too late", []string{"1", "20"}, 0, ErrRetryAfterTooLong},
		{"overflow", []string{"1", "999999999999999999999"}, 0, ErrRetryAfterTooLong},
	} {
		t.Run(tt.name, func(t *testing.T) {
			httpErr := &HTTPError{StatusCode: http.StatusTooManyRequests, RetryAfter: tt.values[0]}
			failure := withRetryAfterMetadata(httpErr, tt.values, now)
			later := now.Add(3 * time.Second)
			delay, err := calculateRetrySchedule(policy, 1, failure, later, deterministicBackoff)
			if tt.cause != nil {
				if !errors.Is(err, tt.cause) {
					t.Fatalf("error=%v, want %v", err, tt.cause)
				}
				return
			}
			want := tt.want
			if want == 0 {
				want, _ = deterministicBackoff(policy, 1)
			}
			if err != nil || delay != want {
				t.Fatalf("delay=%v error=%v, want %v", delay, err, want)
			}
		})
	}
}
