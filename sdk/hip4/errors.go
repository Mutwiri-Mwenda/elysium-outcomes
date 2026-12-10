package hip4

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	ErrRateLimited = errors.New("HIP-4 API rate limited")

	ErrUnexpectedNull = errors.New("unexpected null response")

	ErrInvalidResponse = errors.New("invalid API response")
)

// HTTPError represents a non-success HTTP response
// returned by the upstream API.
type HTTPError struct {
	StatusCode int
	Operation  string
	RequestID  string
	RetryAfter string
	Body       []byte
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf(
		"HIP-4 API operation %q failed: HTTP %d",
		e.Operation,
		e.StatusCode,
	)
}

func (e *HTTPError) Is(target error) bool {
	return target == ErrRateLimited &&
		e.StatusCode == http.StatusTooManyRequests
}

// DecodeError represents a failure to decode or
// validate an upstream API response.
type DecodeError struct {
	Operation string
	Cause     error
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf(
		"HIP-4 API operation %q returned an invalid response",
		e.Operation,
	)
}

func (e *DecodeError) Unwrap() error {
	return e.Cause
}

func (e *DecodeError) Is(target error) bool {
	return target == ErrInvalidResponse
}
