package hip4

import (
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

type TransportError = transport.TransportError

type TransportErrorKind = transport.ErrorKind

type ResponseTooLargeError = transport.ResponseTooLargeError

const (
	TransportErrorRequest  = transport.ErrorKindRequest
	TransportErrorNetwork  = transport.ErrorKindNetwork
	TransportErrorResponse = transport.ErrorKindResponse
)

var ErrResponseTooLarge = transport.ErrResponseTooLarge
