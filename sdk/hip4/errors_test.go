package hip4

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestHTTPError(t *testing.T) {
	err := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
		Operation:  "outcomeMeta",
		RequestID:  "request-123",
		RetryAfter: "10",
		Body:       []byte(`{"error":"unavailable"}`),
	}

	if !strings.Contains(err.Error(), "503") {
		t.Fatal("error message missing status code")
	}

	if !strings.Contains(err.Error(), "outcomeMeta") {
		t.Fatal("error message missing operation")
	}

	var target *HTTPError

	if !errors.As(err, &target) {
		t.Fatal("expected HTTPError")
	}

	if target.StatusCode != http.StatusServiceUnavailable {
		t.Fatal("incorrect HTTP status")
	}

	if target.RequestID != "request-123" {
		t.Fatal("incorrect request ID")
	}

	if target.RetryAfter != "10" {
		t.Fatal("incorrect retry-after value")
	}
}

func TestHTTPErrorRateLimited(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		want       bool
	}{
		{"rate limited", 429, true},
		{"bad request", 400, false},
		{"unauthorized", 401, false},
		{"forbidden", 403, false},
		{"not found", 404, false},
		{"internal server error", 500, false},
		{"bad gateway", 502, false},
		{"service unavailable", 503, false},
		{"gateway timeout", 504, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &HTTPError{
				StatusCode: tt.statusCode,
				Operation:  "outcomeMeta",
			}

			if got := errors.Is(err, ErrRateLimited); got != tt.want {
				t.Fatalf(
					"errors.Is() = %v, want %v",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestHTTPErrorDoesNotExposeBody(t *testing.T) {
	err := &HTTPError{
		StatusCode: http.StatusBadRequest,
		Operation:  "outcomeMeta",
		Body:       []byte("sensitive-response-content"),
	}

	if strings.Contains(
		err.Error(),
		"sensitive-response-content",
	) {
		t.Fatal("error message exposes response body")
	}

	if string(err.Body) != "sensitive-response-content" {
		t.Fatal("raw response body was not preserved")
	}
}

func TestWrappedHTTPError(t *testing.T) {
	original := &HTTPError{
		StatusCode: http.StatusTooManyRequests,
		Operation:  "l2Book",
		RetryAfter: "5",
	}

	wrapped := fmt.Errorf(
		"market synchronization failed: %w",
		original,
	)

	if !errors.Is(wrapped, ErrRateLimited) {
		t.Fatal("wrapped rate limit error not recognized")
	}

	var target *HTTPError

	if !errors.As(wrapped, &target) {
		t.Fatal("wrapped HTTPError not recognized")
	}

	if target.RetryAfter != "5" {
		t.Fatal("retry-after value was not preserved")
	}
}

func TestDecodeError(t *testing.T) {
	cause := errors.New("invalid JSON")

	err := &DecodeError{
		Operation: "outcomeMeta",
		Cause:     cause,
	}

	if !strings.Contains(err.Error(), "outcomeMeta") {
		t.Fatal("error message missing operation")
	}

	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatal("expected ErrInvalidResponse")
	}

	if !errors.Is(err, cause) {
		t.Fatal("underlying cause was not preserved")
	}

	if err.Unwrap() != cause {
		t.Fatal("incorrect underlying cause")
	}
}

func TestDecodeErrorUnexpectedNull(t *testing.T) {
	err := &DecodeError{
		Operation: "outcomeMeta",
		Cause:     ErrUnexpectedNull,
	}

	if !errors.Is(err, ErrUnexpectedNull) {
		t.Fatal("unexpected null error not recognized")
	}

	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatal("invalid response error not recognized")
	}
}

func TestDecodeErrorPreservesJSONError(t *testing.T) {
	var result map[string]any

	cause := json.Unmarshal(
		[]byte(`{"outcomes":`),
		&result,
	)

	if cause == nil {
		t.Fatal("expected JSON syntax error")
	}

	err := &DecodeError{
		Operation: "outcomeMeta",
		Cause:     cause,
	}

	var target *json.SyntaxError

	if !errors.As(err, &target) {
		t.Fatal("JSON syntax error was not preserved")
	}
}

func TestDecodeErrorDoesNotExposeCause(t *testing.T) {
	err := &DecodeError{
		Operation: "outcomeMeta",
		Cause:     errors.New("sensitive-response-content"),
	}

	if strings.Contains(
		err.Error(),
		"sensitive-response-content",
	) {
		t.Fatal("error message exposes underlying response")
	}
}

func TestWrappedDecodeError(t *testing.T) {
	original := &DecodeError{
		Operation: "settledOutcome",
		Cause:     ErrUnexpectedNull,
	}

	wrapped := fmt.Errorf(
		"settlement synchronization failed: %w",
		original,
	)

	if !errors.Is(wrapped, ErrUnexpectedNull) {
		t.Fatal("wrapped null error not recognized")
	}

	if !errors.Is(wrapped, ErrInvalidResponse) {
		t.Fatal("wrapped invalid response not recognized")
	}

	var target *DecodeError

	if !errors.As(wrapped, &target) {
		t.Fatal("wrapped DecodeError not recognized")
	}

	if target.Operation != "settledOutcome" {
		t.Fatal("operation was not preserved")
	}
}
