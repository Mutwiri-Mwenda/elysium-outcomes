package hip4

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
)

func TestRetryableHTTPStatuses(t *testing.T) {
	tests := []struct {
		status int
		want   bool
	}{
		{http.StatusOK, false},
		{http.StatusMovedPermanently, false},
		{http.StatusFound, false},
		{http.StatusTemporaryRedirect, false},
		{http.StatusPermanentRedirect, false},
		{http.StatusBadRequest, false},
		{http.StatusUnauthorized, false},
		{http.StatusForbidden, false},
		{http.StatusNotFound, false},
		{http.StatusMethodNotAllowed, false},
		{http.StatusRequestTimeout, true},
		{http.StatusConflict, false},
		{http.StatusGone, false},
		{http.StatusUnprocessableEntity, false},
		{http.StatusTooManyRequests, true},
		{http.StatusInternalServerError, true},
		{http.StatusNotImplemented, false},
		{http.StatusBadGateway, true},
		{http.StatusServiceUnavailable, true},
		{http.StatusGatewayTimeout, true},
		{http.StatusHTTPVersionNotSupported, false},
		{599, false},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("HTTP_%d", tt.status), func(t *testing.T) {
			err := &HTTPError{
				StatusCode: tt.status,
				Operation:  "outcomeMeta",
			}

			if got := isRetryable(err); got != tt.want {
				t.Fatalf(
					"isRetryable() = %v, want %v",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestRetryableNetworkFailures(t *testing.T) {
	tests := []struct {
		name  string
		cause error
		want  bool
	}{
		{
			name:  "connection reset",
			cause: syscall.ECONNRESET,
			want:  true,
		},
		{
			name:  "connection refused",
			cause: syscall.ECONNREFUSED,
			want:  true,
		},
		{
			name:  "broken pipe",
			cause: syscall.EPIPE,
			want:  true,
		},
		{
			name:  "socket timeout",
			cause: syscall.ETIMEDOUT,
			want:  true,
		},
		{
			name:  "unexpected EOF",
			cause: io.ErrUnexpectedEOF,
			want:  true,
		},
		{
			name:  "EOF",
			cause: io.EOF,
			want:  true,
		},
		{
			name: "temporary DNS failure",
			cause: &net.DNSError{
				Err:         "temporary failure",
				IsTemporary: true,
			},
			want: true,
		},
		{
			name: "DNS timeout",
			cause: &net.DNSError{
				Err:       "timeout",
				IsTimeout: true,
			},
			want: true,
		},
		{
			name: "DNS host not found",
			cause: &net.DNSError{
				Err:        "no such host",
				IsNotFound: true,
			},
			want: false,
		},
		{
			name: "permanent DNS failure",
			cause: &net.DNSError{
				Err: "permanent failure",
			},
			want: false,
		},
		{
			name:  "TLS unknown authority",
			cause: x509.UnknownAuthorityError{},
			want:  false,
		},
		{
			name:  "context cancelled",
			cause: context.Canceled,
			want:  false,
		},
		{
			name:  "deadline exceeded",
			cause: context.DeadlineExceeded,
			want:  false,
		},
		{
			name:  "unknown network error",
			cause: errors.New("unknown failure"),
			want:  false,
		},
		{
			name:  "missing cause",
			cause: nil,
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &TransportError{
				Kind:  TransportErrorNetwork,
				Stage: "execute request",
				Cause: tt.cause,
			}

			if got := isRetryable(err); got != tt.want {
				t.Fatalf(
					"isRetryable() = %v, want %v",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestRetryableInterruptedResponse(t *testing.T) {
	err := &TransportError{
		Kind:  TransportErrorResponse,
		Stage: "read response",
		Cause: io.ErrUnexpectedEOF,
	}

	if !isRetryable(err) {
		t.Fatal("interrupted response should be retryable")
	}
}

func TestNonRetryableFailures(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{
			name: "nil error",
			err:  nil,
		},
		{
			name: "unknown error",
			err:  errors.New("unknown failure"),
		},
		{
			name: "context cancellation",
			err:  context.Canceled,
		},
		{
			name: "context deadline",
			err:  context.DeadlineExceeded,
		},
		{
			name: "oversized response",
			err: &ResponseTooLargeError{
				Limit: 1024,
			},
		},
		{
			name: "oversized response sentinel",
			err:  ErrResponseTooLarge,
		},
		{
			name: "invalid response",
			err:  ErrInvalidResponse,
		},
		{
			name: "unexpected null",
			err:  ErrUnexpectedNull,
		},
		{
			name: "malformed JSON",
			err: &DecodeError{
				Operation: "outcomeMeta",
				Cause:     &json.SyntaxError{},
			},
		},
		{
			name: "invalid request payload",
			err: &TransportError{
				Kind:  TransportErrorRequest,
				Stage: "encode request",
				Cause: errors.New("invalid payload"),
			},
		},
		{
			name: "request error with retryable cause",
			err: &TransportError{
				Kind:  TransportErrorRequest,
				Stage: "encode request",
				Cause: syscall.ECONNRESET,
			},
		},
		{
			name: "unknown transport category",
			err: &TransportError{
				Kind:  TransportErrorKind("unknown"),
				Stage: "unknown",
				Cause: syscall.ECONNRESET,
			},
		},
		{
			name: "unclassified raw network error",
			err:  syscall.ECONNRESET,
		},
		{
			name: "rate limit without HTTP metadata",
			err:  ErrRateLimited,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if isRetryable(tt.err) {
				t.Fatal("failure must not be retried")
			}
		})
	}
}

func TestRetryClassificationWrappedHTTPError(t *testing.T) {
	original := &HTTPError{
		StatusCode: http.StatusServiceUnavailable,
		Operation:  "outcomeMeta",
	}

	err := fmt.Errorf(
		"outer operation: %w",
		fmt.Errorf("inner operation: %w", original),
	)

	if !isRetryable(err) {
		t.Fatal("wrapped HTTP error should remain retryable")
	}
}

func TestRetryClassificationWrappedNetworkError(t *testing.T) {
	original := &TransportError{
		Kind:  TransportErrorNetwork,
		Stage: "execute request",
		Cause: &url.Error{
			Op:  "Post",
			URL: "https://example.com/info",
			Err: syscall.ECONNRESET,
		},
	}

	err := fmt.Errorf("SDK operation: %w", original)

	if !isRetryable(err) {
		t.Fatal("wrapped network error should remain retryable")
	}
}

func TestRetryClassificationWrappedCancellation(t *testing.T) {
	original := &TransportError{
		Kind:  TransportErrorNetwork,
		Stage: "execute request",
		Cause: &url.Error{
			Op:  "Post",
			URL: "https://example.com/info",
			Err: context.Canceled,
		},
	}

	err := fmt.Errorf("SDK operation: %w", original)

	if isRetryable(err) {
		t.Fatal("wrapped cancellation must not be retried")
	}
}

func TestRetryClassificationWrappedOversizedResponse(t *testing.T) {
	original := &ResponseTooLargeError{
		Limit: 1024,
	}

	err := fmt.Errorf("SDK operation: %w", original)

	if isRetryable(err) {
		t.Fatal("wrapped oversized response must not be retried")
	}
}

func TestRetryClassificationCancellationPrecedence(t *testing.T) {
	err := errors.Join(
		context.Canceled,
		&HTTPError{
			StatusCode: http.StatusServiceUnavailable,
		},
	)

	if isRetryable(err) {
		t.Fatal("cancellation must take precedence")
	}
}

type testNetworkTimeout struct{}

func (testNetworkTimeout) Error() string {
	return "network timeout"
}

func (testNetworkTimeout) Timeout() bool {
	return true
}

func (testNetworkTimeout) Temporary() bool {
	return true
}

func TestRetryClassificationNetworkTimeout(t *testing.T) {
	err := &TransportError{
		Kind:  TransportErrorNetwork,
		Stage: "execute request",
		Cause: testNetworkTimeout{},
	}

	if !isRetryable(err) {
		t.Fatal("network timeout should be retryable")
	}
}

func TestRetryClassificationResponseCancellation(t *testing.T) {
	err := &TransportError{
		Kind:  TransportErrorResponse,
		Stage: "read response",
		Cause: context.Canceled,
	}

	if isRetryable(err) {
		t.Fatal("cancelled response must not be retried")
	}
}

func TestRetryClassificationMixedErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		cause  error
		want   bool
	}{
		{"429 permanent read failure", 429, &TransportError{Kind: TransportErrorResponse, Cause: errors.New("permanent")}, false},
		{"404 unexpected EOF", 404, &TransportError{Kind: TransportErrorResponse, Cause: io.ErrUnexpectedEOF}, true},
		{"429 reset", 429, &TransportError{Kind: TransportErrorResponse, Cause: syscall.ECONNRESET}, true},
		{"429 transport timeout", 429, &TransportError{Kind: TransportErrorResponse, Cause: syscall.ETIMEDOUT}, true},
		{"429 deadline", 429, &TransportError{Kind: TransportErrorResponse, Cause: context.DeadlineExceeded}, false},
		{"429 cancelled", 429, context.Canceled, false},
		{"503 oversized", 503, &ResponseTooLargeError{Limit: 8}, false},
		{"429 invalid response", 429, ErrInvalidResponse, false},
		{"429 unexpected null", 429, ErrUnexpectedNull, false},
		{"429 request error", 429, &TransportError{Kind: TransportErrorRequest, Cause: io.EOF}, false},
		{"429 unknown kind", 429, &TransportError{Cause: io.EOF}, false},
		{"429 DNS not found", 429, &TransportError{Kind: TransportErrorNetwork, Cause: &net.DNSError{IsNotFound: true, IsTimeout: true}}, false},
		{"429 observation blocked", 429, &cooldownObservationError{cause: ErrCooldownBlocked}, false},
		{"429 observation unavailable", 429, &cooldownObservationError{cause: ErrAdmissionUnavailable}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			httpErr := &HTTPError{StatusCode: tt.status}
			for _, joined := range []error{errors.Join(httpErr, tt.cause), errors.Join(tt.cause, httpErr)} {
				for _, failure := range []error{joined, fmt.Errorf("outer: %w", joined)} {
					if got := isRetryable(failure); got != tt.want {
						t.Errorf("isRetryable(%v) = %t, want %t", failure, got, tt.want)
					}
				}
			}
		})
	}

	cause := errors.New("private observation details")
	observation := &cooldownObservationError{cause: cause}
	attempt := errors.Join(&HTTPError{StatusCode: 429},
		&TransportError{Kind: TransportErrorResponse, Cause: io.ErrUnexpectedEOF})
	joined := errors.Join(attempt, observation)
	var marker *cooldownObservationError
	if isRetryable(joined) || !errors.As(joined, &marker) || !errors.Is(joined, cause) ||
		!errors.Is(joined, ErrRateLimited) || !errors.Is(joined, io.ErrUnexpectedEOF) ||
		strings.Contains(joined.Error(), cause.Error()) {
		t.Fatalf("observation marker lost terminal classification, identities, or sanitization: %v", joined)
	}
}
