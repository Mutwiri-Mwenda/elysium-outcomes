package hip4

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestRetryErrorPreservesCauses(t *testing.T) {
	upstream := &HTTPError{
		StatusCode: http.StatusTooManyRequests,
		Operation:  "outcomeMeta",
		RetryAfter: "3",
		RequestID:  "request-123",
	}

	err := &RetryError{
		Attempts:  2,
		LastError: upstream,
		Reason:    ErrRetryBudgetExhausted,
	}

	if !errors.Is(err, ErrRateLimited) {
		t.Fatal("rate limit error was lost")
	}

	if !errors.Is(err, ErrRetryBudgetExhausted) {
		t.Fatal("retry termination reason was lost")
	}

	var httpErr *HTTPError

	if !errors.As(err, &httpErr) {
		t.Fatal("HTTP error was lost")
	}

	if httpErr != upstream {
		t.Fatal("original HTTP error was not preserved")
	}

	if httpErr.RequestID != "request-123" {
		t.Fatal("request ID was lost")
	}

	if httpErr.RetryAfter != "3" {
		t.Fatal("Retry-After header was lost")
	}
}

func TestRetryErrorAttemptsExhausted(t *testing.T) {
	err := &RetryError{
		Attempts: 3,
		LastError: &HTTPError{
			StatusCode: http.StatusServiceUnavailable,
			Operation:  "outcomeMeta",
		},
		Reason: ErrRetryAttemptsExhausted,
	}

	if !errors.Is(err, ErrRetryAttemptsExhausted) {
		t.Fatal("attempt exhaustion was not preserved")
	}

	if !strings.Contains(err.Error(), "3 attempt(s)") {
		t.Fatalf("unexpected error message: %s", err.Error())
	}
}

func TestRetryErrorCancellation(t *testing.T) {
	upstream := errors.New("upstream failure")

	err := &RetryError{
		Attempts:  1,
		LastError: upstream,
		Reason:    context.Canceled,
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation was not preserved")
	}

	if !errors.Is(err, upstream) {
		t.Fatal("upstream failure was not preserved")
	}
}

func TestRetryErrorDoesNotExposeSensitiveCauses(t *testing.T) {
	err := &RetryError{
		Attempts: 1,
		LastError: errors.New(
			"secret-upstream-token",
		),
		Reason: errors.New(
			"secret-termination-detail",
		),
	}

	message := err.Error()

	for _, secret := range []string{
		"secret-upstream-token",
		"secret-termination-detail",
	} {
		if strings.Contains(message, secret) {
			t.Fatal("sensitive error details were exposed")
		}
	}
}

func TestRetryErrorUnwrap(t *testing.T) {
	upstream := errors.New("upstream")
	reason := errors.New("termination")

	tests := []struct {
		name string
		err  RetryError
		want int
	}{
		{
			name: "both causes",
			err: RetryError{
				LastError: upstream,
				Reason:    reason,
			},
			want: 2,
		},
		{
			name: "upstream only",
			err: RetryError{
				LastError: upstream,
			},
			want: 1,
		},
		{
			name: "reason only",
			err: RetryError{
				Reason: reason,
			},
			want: 1,
		},
		{
			name: "no causes",
			err:  RetryError{},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			causes := tt.err.Unwrap()

			if len(causes) != tt.want {
				t.Fatalf(
					"causes = %d, want %d",
					len(causes),
					tt.want,
				)
			}

			for _, cause := range causes {
				if cause == nil {
					t.Fatal("nil cause returned")
				}
			}
		})
	}
}

func TestWrappedRetryError(t *testing.T) {
	original := &RetryError{
		Attempts: 2,
		LastError: &HTTPError{
			StatusCode: http.StatusTooManyRequests,
		},
		Reason: ErrRetryBudgetExhausted,
	}

	wrapped := fmt.Errorf(
		"operation failed: %w",
		original,
	)

	if !errors.Is(wrapped, ErrRateLimited) {
		t.Fatal("wrapped rate limit error was lost")
	}

	if !errors.Is(wrapped, ErrRetryBudgetExhausted) {
		t.Fatal("wrapped termination reason was lost")
	}

	var retryErr *RetryError

	if !errors.As(wrapped, &retryErr) {
		t.Fatal("wrapped retry error was lost")
	}

	if retryErr.Attempts != 2 {
		t.Fatal("attempt count was lost")
	}
}
