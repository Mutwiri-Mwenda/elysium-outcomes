package hip4

import (
	"errors"
	"fmt"
)

var (
	// ErrInvalidRateLimitConfig identifies an invalid local admission configuration.
	ErrInvalidRateLimitConfig = errors.New(
		"invalid rate limit configuration",
	)

	// ErrUnknownEndpointWeight identifies an operation without an established weight model.
	ErrUnknownEndpointWeight = errors.New(
		"unknown endpoint weight",
	)

	// ErrDynamicEndpointWeight identifies an operation requiring response-dependent admission accounting.
	ErrDynamicEndpointWeight = errors.New(
		"endpoint requires dynamic weight accounting",
	)

	// ErrInvalidRequestWeight identifies a nonpositive request weight.
	ErrInvalidRequestWeight = errors.New(
		"invalid request weight",
	)

	// ErrRequestWeightExceedsBurst identifies a request that cannot fit within the configured burst.
	ErrRequestWeightExceedsBurst = errors.New(
		"request weight exceeds burst capacity",
	)

	// ErrAdmissionQueueFull identifies a request rejected because the bounded waiter queue is full.
	ErrAdmissionQueueFull = errors.New(
		"admission queue is full",
	)
)

// RateLimitConfigError identifies an invalid
// rate limiter configuration field.
type RateLimitConfigError struct {
	// Field names the invalid configuration field.
	Field string
	// Reason describes the configuration constraint.
	Reason string
}

// Error returns the contextual diagnostic for this failure.
func (e *RateLimitConfigError) Error() string {
	return fmt.Sprintf(
		"invalid rate limit configuration: %s: %s",
		e.Field,
		e.Reason,
	)
}

// Is matches ErrInvalidRateLimitConfig.
func (e *RateLimitConfigError) Is(target error) bool {
	return target == ErrInvalidRateLimitConfig
}

// EndpointWeightError identifies an endpoint whose
// request weight cannot safely be determined.
type EndpointWeightError struct {
	// Operation names the operation without safe fixed accounting.
	Operation string
	// Reason retains the weight-classification failure.
	Reason error
}

// Error returns the contextual diagnostic for this failure.
func (e *EndpointWeightError) Error() string {
	return fmt.Sprintf(
		"cannot determine weight for operation %q: %v",
		e.Operation,
		e.Reason,
	)
}

// Unwrap exposes the underlying cause for errors.Is and errors.As.
func (e *EndpointWeightError) Unwrap() error {
	return e.Reason
}
