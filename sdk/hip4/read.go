package hip4

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// executeReadInfo executes a validated logical read
// operation using the client's retry policy, operation
// budget, and shared admission controller.
//
// The original payload is serialized once.
//
// Every physical HTTP attempt independently acquires
// admission using the prepared request's weight.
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

	// Preserve the existing invalid-operation
	// error contract.
	if operation == "" {
		return nil, fmt.Errorf(
			"read operation name must not be empty",
		)
	}

	if err := client.rateLimiter.validate(); err != nil {
		return nil, err
	}

	var prepared *preparedReadRequest

	return executeWithRetry(
		ctx,
		client.retryPolicy,
		client.retryBudget,
		func(operationContext context.Context) (*T, error) {
			var reserve time.Duration
			if prepared == nil {
				request, err := prepareWeightedReadRequest(
					operation,
					payload,
					client.rateLimiter.Config(),
				)

				if err != nil {
					return nil, err
				}

				prepared = request
			} else {
				// Preparation already succeeded on the first attempt.
				reserve = client.retryBudget.MinAttemptBudget
			}

			return executeAdmittedAttempt[T](
				operationContext,
				client,
				prepared,
				allowNull,
				reserve,
			)
		},
	)
}

// prepareReadPayload serializes the original request
// into a privately owned JSON snapshot.
func prepareReadPayload(
	payload any,
) (json.RawMessage, error) {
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
