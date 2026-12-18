package hip4

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/coder/websocket"
)

type streamFailureKind uint8

const (
	streamFailureUnknown streamFailureKind = iota
	streamFailureConnect
	streamFailureRead
	streamFailureWrite
	streamFailureProtocol
	streamFailureUpstream
	streamFailureConsumer
)

type streamFailure struct {
	kind streamFailureKind
	op   string
	err  error
}

func (e *streamFailure) Error() string {
	return e.op + ": " + e.err.Error()
}

func (e *streamFailure) Unwrap() error {
	return e.err
}

func newStreamFailure(
	kind streamFailureKind,
	op string,
	err error,
) error {
	if err == nil {
		return nil
	}

	return &streamFailure{
		kind: kind,
		op:   op,
		err:  err,
	}
}

func isRetryableStreamFailure(
	ctx context.Context,
	err error,
) bool {
	if errors.Is(err, ErrStreamInterestChanged) {
		return ctx.Err() == nil
	}
	if err == nil || ctx.Err() != nil {
		return false
	}

	if errors.Is(err, context.Canceled) {
		return false
	}

	var failure *streamFailure

	if !errors.As(err, &failure) {
		return false
	}

	switch failure.kind {
	case streamFailureRead, streamFailureWrite:
		return isTransientStreamTransportError(failure.err)
	default:
		return false
	}
}

func isTransientStreamTransportError(err error) bool {
	if status := websocket.CloseStatus(err); status != -1 {
		switch status {
		case websocket.StatusGoingAway,
			websocket.StatusAbnormalClosure,
			websocket.StatusInternalError,
			websocket.StatusServiceRestart,
			websocket.StatusTryAgainLater:
			return true
		default:
			return false
		}
	}

	if errors.Is(err, context.Canceled) {
		return false
	}

	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.ErrClosedPipe) {
		return true
	}

	var networkError net.Error

	if errors.As(err, &networkError) {
		return networkError.Timeout()
	}

	return false
}
