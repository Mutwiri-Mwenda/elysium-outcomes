package hip4

import (
	"context"
	"encoding/json"
	"fmt"
)

// executeReadInfo executes a read-only HIP-4 information
// request using the client's configured retry policy.
//
// It must only be used for operations whose repeated
// execution does not create externally visible state changes.
func executeReadInfo[T any](
	ctx context.Context,
	client *Client,
	operation string,
	payload any,
	allowNull bool,
) (*T, error) {
	if client == nil || client.transport == nil {
		return nil, fmt.Errorf(
			"HIP-4 client is not initialized",
		)
	}

	if ctx == nil {
		return nil, fmt.Errorf(
			"read operation context must not be nil",
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if operation == "" {
		return nil, fmt.Errorf(
			"read operation name must not be empty",
		)
	}

	var prepared json.RawMessage

	return executeWithRetry(
		ctx,
		client.retryPolicy,
		client.retryBudget,
		func(operationContext context.Context) (*T, error) {
			if prepared == nil {
				body, err := prepareReadPayload(payload)

				if err != nil {
					return nil, err
				}

				prepared = body
			}

			return executeInfo[T](
				operationContext,
				client,
				operation,
				prepared,
				allowNull,
			)
		},
	)
}

// prepareReadPayload creates a serialized snapshot of
// the request payload before its first HTTP dispatch.
func prepareReadPayload(payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)

	if err != nil {
		return nil, &TransportError{
			Kind:  TransportErrorRequest,
			Stage: "encode read request",
			Cause: err,
		}
	}

	return json.RawMessage(body), nil
}
