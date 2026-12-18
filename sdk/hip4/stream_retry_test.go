package hip4

import (
	"context"
	"errors"
	"testing"

	"github.com/coder/websocket"
)

func TestStreamRetryCloseStatus(t *testing.T) {
	tests := []struct {
		name string
		code websocket.StatusCode
		want bool
	}{
		{"normal closure", websocket.StatusNormalClosure, false},
		{"going away", websocket.StatusGoingAway, true},
		{"abnormal closure", websocket.StatusAbnormalClosure, true},
		{"internal error", websocket.StatusInternalError, true},
		{"service restart", websocket.StatusServiceRestart, true},
		{"try again later", websocket.StatusTryAgainLater, true},
		{"protocol error", websocket.StatusProtocolError, false},
		{"unsupported data", websocket.StatusUnsupportedData, false},
		{"invalid payload", websocket.StatusInvalidFramePayloadData, false},
		{"policy violation", websocket.StatusPolicyViolation, false},
		{"message too big", websocket.StatusMessageTooBig, false},
		{"unknown status", websocket.StatusCode(4000), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := newStreamFailure(
				streamFailureRead,
				"read market stream",
				websocket.CloseError{
					Code: tt.code,
				},
			)

			got := isRetryableStreamFailure(
				context.Background(),
				err,
			)

			if got != tt.want {
				t.Fatalf(
					"expected retryable=%v, got %v",
					tt.want,
					got,
				)
			}
		})
	}
}

func TestStreamRetryUnknownTransportError(t *testing.T) {
	for _, kind := range []streamFailureKind{
		streamFailureRead,
		streamFailureWrite,
	} {
		err := newStreamFailure(
			kind,
			"transport operation",
			errors.New("unclassified transport failure"),
		)

		if isRetryableStreamFailure(
			context.Background(),
			err,
		) {
			t.Fatal("unknown transport error must not be retried")
		}
	}
}
