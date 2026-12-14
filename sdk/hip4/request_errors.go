package hip4

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidReadRequest = errors.New(
		"invalid HIP-4 read request",
	)

	ErrMissingRequestType = errors.New(
		"missing request type",
	)

	ErrInvalidRequestType = errors.New(
		"invalid request type",
	)

	ErrDuplicateRequestField = errors.New(
		"duplicate request field",
	)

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
	Reason error
}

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

func (e *RequestValidationError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Reason
}

func (e *RequestValidationError) Is(target error) bool {
	return target == ErrInvalidReadRequest
}
