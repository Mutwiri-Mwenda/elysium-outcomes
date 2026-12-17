package hip4

import (
	"errors"
	"fmt"
)

// ErrRetryAttemptsExhausted identifies a read that reached its configured attempt limit.
var ErrRetryAttemptsExhausted = errors.New(
	"retry attempts exhausted",
)

// RetryError describes why a retryable operation
// terminated after one or more execution attempts.
//
// LastError preserves the most recent operation failure.
// Reason describes why further execution was stopped.
type RetryError struct {
	// Attempts counts attempts made by the retry executor, including a final failure before HTTP dispatch.
	Attempts int
	// LastError retains the most recent operation failure.
	LastError error
	// Reason retains the reason no further attempt was made.
	Reason error
}

// Error deliberately excludes underlying error details
// to avoid exposing sensitive upstream response data.
func (e *RetryError) Error() string {
	return fmt.Sprintf(
		"HIP-4 retry operation stopped after %d attempt(s)",
		e.Attempts,
	)
}

// Unwrap preserves both the operation failure and
// the retry termination reason.
func (e *RetryError) Unwrap() []error {
	var causes []error

	if e.LastError != nil {
		causes = append(causes, e.LastError)
	}

	if e.Reason != nil {
		causes = append(causes, e.Reason)
	}

	return causes
}
