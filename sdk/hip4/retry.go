package hip4

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"
)

func isRetryable(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	if errors.Is(err, ErrResponseTooLarge) ||
		errors.Is(err, ErrInvalidResponse) ||
		errors.Is(err, ErrUnexpectedNull) {
		return false
	}

	var observationErr *cooldownObservationError
	if errors.As(err, &observationErr) {
		return false
	}

	var transportErr *TransportError
	if errors.As(err, &transportErr) {
		switch transportErr.Kind {
		case TransportErrorNetwork, TransportErrorResponse:
			return isRetryableNetworkError(transportErr.Cause)
		default:
			return false
		}
	}

	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		return false
	}

	switch httpErr.StatusCode {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isRetryableNetworkError(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	if errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ETIMEDOUT) {
		return true
	}

	var dnsErr *net.DNSError

	if errors.As(err, &dnsErr) {
		return !dnsErr.IsNotFound &&
			(dnsErr.IsTemporary || dnsErr.IsTimeout)
	}

	var netErr net.Error

	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}

	return false
}
