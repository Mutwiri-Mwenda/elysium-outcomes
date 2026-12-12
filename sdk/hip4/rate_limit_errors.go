package hip4

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidRateLimitConfig = errors.New(
		"invalid rate limit configuration",
	)

	ErrUnknownEndpointWeight = errors.New(
		"unknown endpoint weight",
	)

	ErrDynamicEndpointWeight = errors.New(
		"endpoint requires dynamic weight accounting",
	)

	ErrInvalidRequestWeight = errors.New(
		"invalid request weight",
	)

	ErrRequestWeightExceedsBurst = errors.New(
		"request weight exceeds burst capacity",
	)

	ErrAdmissionQueueFull = errors.New(
		"admission queue is full",
	)
)

// RateLimitConfigError identifies an invalid
// rate limiter configuration field.
type RateLimitConfigError struct {
	Field  string
	Reason string
}

func (e *RateLimitConfigError) Error() string {
	return fmt.Sprintf(
		"invalid rate limit configuration: %s: %s",
		e.Field,
		e.Reason,
	)
}

func (e *RateLimitConfigError) Is(target error) bool {
	return target == ErrInvalidRateLimitConfig
}

// EndpointWeightError identifies an endpoint whose
// request weight cannot safely be determined.
type EndpointWeightError struct {
	Operation string
	Reason    error
}

func (e *EndpointWeightError) Error() string {
	return fmt.Sprintf(
		"cannot determine weight for operation %q: %v",
		e.Operation,
		e.Reason,
	)
}

func (e *EndpointWeightError) Unwrap() error {
	return e.Reason
}
