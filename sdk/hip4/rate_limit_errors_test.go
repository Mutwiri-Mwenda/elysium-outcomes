package hip4

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestRateLimitConfigError(t *testing.T) {
	err := &RateLimitConfigError{
		Field:  "BurstWeight",
		Reason: "must be positive",
	}

	if !errors.Is(err, ErrInvalidRateLimitConfig) {
		t.Fatal("configuration error classification failed")
	}

	wrapped := fmt.Errorf("initialize limiter: %w", err)

	var typed *RateLimitConfigError

	if !errors.As(wrapped, &typed) {
		t.Fatal("typed configuration error was lost")
	}

	if typed.Field != "BurstWeight" {
		t.Fatal("incorrect configuration field")
	}

	if !strings.Contains(err.Error(), "BurstWeight") {
		t.Fatal("missing field in error message")
	}

	if !strings.Contains(err.Error(), "must be positive") {
		t.Fatal("missing reason in error message")
	}

	if errors.Is(err, ErrAdmissionQueueFull) {
		t.Fatal("incorrect error classification")
	}
}

func TestEndpointWeightError(t *testing.T) {
	tests := []struct {
		name   string
		reason error
	}{
		{
			name:   "unknown",
			reason: ErrUnknownEndpointWeight,
		},
		{
			name:   "dynamic",
			reason: ErrDynamicEndpointWeight,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &EndpointWeightError{
				Operation: "testOperation",
				Reason:    tt.reason,
			}

			wrapped := fmt.Errorf("admission: %w", err)

			if !errors.Is(wrapped, tt.reason) {
				t.Fatal("underlying reason was lost")
			}

			var typed *EndpointWeightError

			if !errors.As(wrapped, &typed) {
				t.Fatal("typed endpoint error was lost")
			}

			if typed.Operation != "testOperation" {
				t.Fatal("incorrect operation")
			}

			if !strings.Contains(
				err.Error(),
				"testOperation",
			) {
				t.Fatal("missing operation in error message")
			}
		})
	}
}
