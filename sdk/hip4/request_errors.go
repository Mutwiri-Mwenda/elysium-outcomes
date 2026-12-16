package hip4

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidReadRequest identifies a payload rejected before admission or HTTP dispatch.
	ErrInvalidReadRequest = errors.New(
		"invalid HIP-4 read request",
	)

	// ErrMissingRequestType identifies a read payload without a type field.
	ErrMissingRequestType = errors.New(
		"missing request type",
	)

	// ErrInvalidRequestType identifies a missing, empty or invalid operation name.
	ErrInvalidRequestType = errors.New(
		"invalid request type",
	)

	// ErrDuplicateRequestField identifies a duplicate top-level request key.
	ErrDuplicateRequestField = errors.New(
		"duplicate request field",
	)

	// ErrOperationMismatch identifies a declared operation differing from the payload type.
	ErrOperationMismatch = errors.New(
		"operation does not match request type",
	)
)

// RequestValidationError describes a request rejected
// before admission or network execution.
//
// Error messages intentionally exclude raw payloads
// and arbitrary request field values.
type RequestValidationError struct {
	// Reason retains the pre-dispatch validation failure.
	Reason error
}

// Error returns the contextual diagnostic for this failure.
func (e *RequestValidationError) Error() string {
	if e == nil || e.Reason == nil {
		return ErrInvalidReadRequest.Error()
	}

	return fmt.Sprintf(
		"%s: %s",
		ErrInvalidReadRequest,
		e.Reason,
	)
}

// Unwrap exposes the underlying cause for errors.Is and errors.As.
func (e *RequestValidationError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Reason
}

// Is matches ErrInvalidReadRequest.
func (e *RequestValidationError) Is(target error) bool {
	return target == ErrInvalidReadRequest
}
