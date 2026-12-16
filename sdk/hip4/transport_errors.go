package hip4

import (
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

// TransportError aliases the typed HTTP preparation, network or response failure.
// Kind identifies the failure class, Stage identifies the phase, and Cause is
// the underlying error exposed by Unwrap. Error omits raw cause details; callers
// must sanitize Cause before including it in logs or public responses.
type TransportError = transport.TransportError

// TransportErrorKind classifies the stage of an HTTP transport failure.
type TransportErrorKind = transport.ErrorKind

// ResponseTooLargeError reports a body exceeding the configured response byte limit.
// Its Limit field is the configured maximum number of response bytes.
type ResponseTooLargeError = transport.ResponseTooLargeError

const (
	// TransportErrorRequest identifies failure while constructing or encoding a request.
	TransportErrorRequest = transport.ErrorKindRequest
	// TransportErrorNetwork identifies an HTTP network failure.
	TransportErrorNetwork = transport.ErrorKindNetwork
	// TransportErrorResponse identifies failure while reading an HTTP response.
	TransportErrorResponse = transport.ErrorKindResponse
)

// ErrResponseTooLarge identifies a body exceeding the configured response byte limit.
var ErrResponseTooLarge = transport.ErrResponseTooLarge
