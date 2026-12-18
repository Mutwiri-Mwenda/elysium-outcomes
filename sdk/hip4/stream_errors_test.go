package hip4

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestStreamFailureClassification(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			"connection lost",
			newStreamFailure(
				streamFailureRead,
				"read market stream",
				io.EOF,
			),
			true,
		},
		{
			"read timeout",
			newStreamFailure(
				streamFailureRead,
				"read market stream",
				context.DeadlineExceeded,
			),
			true,
		},
		{
			"write failure",
			newStreamFailure(
				streamFailureWrite,
				"write heartbeat",
				io.ErrClosedPipe,
			),
			true,
		},
		{
			"cancelled operation",
			newStreamFailure(
				streamFailureRead,
				"read market stream",
				context.Canceled,
			),
			false,
		},
		{
			"protocol failure",
			newStreamFailure(
				streamFailureProtocol,
				"decode message",
				errors.New("invalid payload"),
			),
			false,
		},
		{
			"upstream rejection",
			newStreamFailure(
				streamFailureUpstream,
				"subscribe",
				errors.New("subscription rejected"),
			),
			false,
		},
		{
			"consumer failure",
			newStreamFailure(
				streamFailureConsumer,
				"deliver snapshot",
				errors.New("consumer stopped"),
			),
			false,
		},
		{
			"connection failure",
			newStreamFailure(
				streamFailureConnect,
				"connect",
				io.EOF,
			),
			false,
		},
		{
			"unknown failure",
			errors.New("unknown error"),
			false,
		},
		{
			"no failure",
			nil,
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isRetryableStreamFailure(
				context.Background(),
				tt.err,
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

func TestStreamFailureCancelledParent(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	err := newStreamFailure(
		streamFailureRead,
		"read market stream",
		io.EOF,
	)

	if isRetryableStreamFailure(ctx, err) {
		t.Fatal("cancelled parent must prevent reconnection")
	}
}

func TestStreamFailurePreservesCause(t *testing.T) {
	err := newStreamFailure(
		streamFailureRead,
		"read market stream",
		io.EOF,
	)

	if !errors.Is(err, io.EOF) {
		t.Fatal("underlying error was not preserved")
	}

	var failure *streamFailure

	if !errors.As(err, &failure) {
		t.Fatal("typed stream failure was not preserved")
	}

	if failure.kind != streamFailureRead {
		t.Fatal("incorrect failure classification")
	}
}
