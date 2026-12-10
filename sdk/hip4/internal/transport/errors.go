package transport

import (
	"errors"
	"fmt"
)

var ErrResponseTooLarge = errors.New(
	"response exceeds maximum size",
)

type ErrorKind string

const (
	ErrorKindRequest  ErrorKind = "request"
	ErrorKindNetwork  ErrorKind = "network"
	ErrorKindResponse ErrorKind = "response"
)

type TransportError struct {
	Kind  ErrorKind
	Stage string
	Cause error
}

func (e *TransportError) Error() string {
	return fmt.Sprintf(
		"transport %s error during %s",
		e.Kind,
		e.Stage,
	)
}

func (e *TransportError) Unwrap() error {
	return e.Cause
}

type ResponseTooLargeError struct {
	Limit int64
}

func (e *ResponseTooLargeError) Error() string {
	return fmt.Sprintf(
		"response exceeds maximum size of %d bytes",
		e.Limit,
	)
}

func (e *ResponseTooLargeError) Is(target error) bool {
	return target == ErrResponseTooLarge
}
