package hip4

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	// ErrRateLimited identifies an HTTP 429 response when matched through errors.Is.
	ErrRateLimited = errors.New("HIP-4 API rate limited")

	// ErrUnexpectedNull identifies a null response where an observed object was required.
	ErrUnexpectedNull = errors.New("unexpected null response")

	// ErrInvalidResponse identifies a response decoding or validation failure.
	ErrInvalidResponse = errors.New("invalid API response")
)

// HTTPError represents a non-success HTTP response
// returned by the upstream API.
type HTTPError struct {
	// StatusCode is the upstream non-success HTTP status.
	StatusCode int
	// Operation identifies the requested Info operation.
	Operation string
	// RequestID retains upstream request correlation metadata when present.
	RequestID string
	// RetryAfter retains the first throttle header text; normalized retry handling uses the full header observation.
	RetryAfter string
	// Body retains a complete upstream body only when safely available; do not expose it directly to application users.
	Body []byte
}

// Error returns the contextual diagnostic for this failure.
func (e *HTTPError) Error() string {
	return fmt.Sprintf(
		"HIP-4 API operation %q failed: HTTP %d",
		e.Operation,
		e.StatusCode,
	)
}

// Is matches ErrRateLimited only for an HTTP 429 response.
func (e *HTTPError) Is(target error) bool {
	return target == ErrRateLimited &&
		e.StatusCode == http.StatusTooManyRequests
}

// DecodeError represents a failure to decode or
// validate an upstream API response.
type DecodeError struct {
	// Operation identifies the read whose response failed validation.
	Operation string
	// Cause retains the underlying decode or model error for errors.Is/errors.As.
	Cause error
}

// Error returns the contextual diagnostic for this failure.
func (e *DecodeError) Error() string {
	return fmt.Sprintf(
		"HIP-4 API operation %q returned an invalid response",
		e.Operation,
	)
}

// Unwrap exposes the underlying cause for errors.Is and errors.As.
func (e *DecodeError) Unwrap() error {
	return e.Cause
}

// Is matches ErrInvalidResponse.
func (e *DecodeError) Is(target error) bool {
	return target == ErrInvalidResponse
}
