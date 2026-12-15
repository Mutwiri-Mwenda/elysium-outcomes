package hip4

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

func isSuccessStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

func newHTTPError(operation string, resp *transport.Response, complete bool) error {
	failure := &HTTPError{
		StatusCode: resp.StatusCode,
		Operation:  operation,
		RequestID:  resp.Header.Get("X-Request-ID"),
		RetryAfter: resp.Header.Get("Retry-After"),
	}
	if complete {
		failure.Body = bytes.Clone(resp.Body)
	}

	return withRetryAfterMetadata(failure, resp.Header.Values("Retry-After"), time.Now())
}

func decodeResponse[T any](
	operation string,
	resp *transport.Response,
	allowNull bool,
) (*T, error) {
	if resp == nil {
		return nil, &DecodeError{
			Operation: operation,
			Cause:     fmt.Errorf("missing HTTP response"),
		}
	}

	if !isSuccessStatus(resp.StatusCode) {
		return nil, newHTTPError(operation, resp, true)
	}

	body := bytes.TrimSpace(resp.Body)

	if len(body) == 0 {
		return nil, &DecodeError{
			Operation: operation,
			Cause:     fmt.Errorf("empty response body"),
		}
	}

	if bytes.Equal(body, []byte("null")) {
		if allowNull {
			return nil, nil
		}

		return nil, &DecodeError{
			Operation: operation,
			Cause:     ErrUnexpectedNull,
		}
	}

	var result T

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, &DecodeError{
			Operation: operation,
			Cause:     err,
		}
	}

	return &result, nil
}

func executeInfo[T any](
	ctx context.Context,
	client *Client,
	operation string,
	payload any,
	allowNull bool,
) (*T, error) {
	if client == nil || client.transport == nil {
		return nil, fmt.Errorf("HIP-4 client is not initialized")
	}

	resp, err := client.transport.PostInfo(ctx, payload)
	if err != nil {
		failure := fmt.Errorf(
			"HIP-4 API operation %q: %w",
			operation,
			err,
		)
		if resp != nil && !isSuccessStatus(resp.StatusCode) {
			return nil, errors.Join(newHTTPError(operation, resp, false), failure)
		}
		return nil, failure
	}

	return decodeResponse[T](
		operation,
		resp,
		allowNull,
	)
}
