package hip4

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// preparedReadRequest contains the validated request
// snapshot and its assigned admission weight.
//
// Its payload is privately owned and must not be
// modified after preparation.
type preparedReadRequest struct {
	operation string
	payload   json.RawMessage
	weight    int
}

func invalidReadRequest(
	reason error,
) *RequestValidationError {
	return &RequestValidationError{
		Reason: reason,
	}
}

// extractRequestType validates the top-level JSON
// object and extracts its unique request type.
//
// Duplicate top-level fields are rejected to avoid
// ambiguous request interpretation.
//
// Endpoint-specific fields are validated separately
// by the corresponding domain request builders.
func extractRequestType(
	payload json.RawMessage,
) (string, error) {
	decoder := json.NewDecoder(
		bytes.NewReader(payload),
	)

	opening, err := decoder.Token()

	if err != nil {
		return "", invalidReadRequest(
			ErrInvalidReadRequest,
		)
	}

	if opening != json.Delim('{') {
		return "", invalidReadRequest(
			ErrInvalidReadRequest,
		)
	}

	seen := make(map[string]struct{})

	var requestType string
	var hasType bool

	for decoder.More() {
		token, err := decoder.Token()

		if err != nil {
			return "", invalidReadRequest(
				ErrInvalidReadRequest,
			)
		}

		key, ok := token.(string)

		if !ok {
			return "", invalidReadRequest(
				ErrInvalidReadRequest,
			)
		}

		if _, exists := seen[key]; exists {
			return "", invalidReadRequest(
				ErrDuplicateRequestField,
			)
		}

		seen[key] = struct{}{}

		var value json.RawMessage

		if err := decoder.Decode(&value); err != nil {
			return "", invalidReadRequest(
				ErrInvalidReadRequest,
			)
		}

		if key != "type" {
			// Reject case-insensitive aliases that
			// another JSON parser might interpret
			// as the canonical request type.
			if strings.EqualFold(key, "type") {
				return "", invalidReadRequest(
					ErrInvalidRequestType,
				)
			}

			continue
		}

		hasType = true

		if bytes.Equal(
			bytes.TrimSpace(value),
			[]byte("null"),
		) {
			return "", invalidReadRequest(
				ErrInvalidRequestType,
			)
		}

		if err := json.Unmarshal(
			value,
			&requestType,
		); err != nil {
			return "", invalidReadRequest(
				ErrInvalidRequestType,
			)
		}

		if requestType == "" ||
			strings.TrimSpace(requestType) != requestType {
			return "", invalidReadRequest(
				ErrInvalidRequestType,
			)
		}
	}

	closing, err := decoder.Token()

	if err != nil || closing != json.Delim('}') {
		return "", invalidReadRequest(
			ErrInvalidReadRequest,
		)
	}

	// A complete request must contain exactly one
	// JSON object, with no trailing JSON values.
	if _, err := decoder.Token(); err != io.EOF {
		return "", invalidReadRequest(
			ErrInvalidReadRequest,
		)
	}

	if !hasType {
		return "", invalidReadRequest(
			ErrMissingRequestType,
		)
	}

	return requestType, nil
}

// prepareWeightedReadRequest creates a validated,
// privately owned request snapshot.
//
// It performs no network operations, consumes no
// admission tokens, and acquires no permits.
func prepareWeightedReadRequest(
	operation string,
	payload any,
	config RateLimitConfig,
) (*preparedReadRequest, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	if operation == "" ||
		strings.TrimSpace(operation) != operation {
		return nil, invalidReadRequest(
			ErrInvalidRequestType,
		)
	}

	body, err := prepareReadPayload(payload)

	if err != nil {
		return nil, err
	}

	requestType, err := extractRequestType(body)

	if err != nil {
		return nil, err
	}

	if requestType != operation {
		return nil, invalidReadRequest(
			ErrOperationMismatch,
		)
	}

	weight, err := FixedEndpointWeight(requestType)

	if err != nil {
		return nil, err
	}

	if err := config.ValidateWeight(weight); err != nil {
		return nil, err
	}

	return &preparedReadRequest{
		operation: operation,
		payload:   body,
		weight:    weight,
	}, nil
}
