package hip4

import (
	"context"
	"encoding/json"
	"testing"
)

// newIsolatedFixtureClient prevents unrelated tests sharing tokens or cooldowns.
func newIsolatedFixtureClient(t *testing.T, cfg Config) (*Client, error) {
	t.Helper()
	limiter, err := NewRateLimiter(DefaultRateLimitConfig())
	if err != nil {
		return nil, err
	}
	cfg.RateLimiter = limiter
	client, err := NewClient(cfg)
	if err == nil {
		t.Cleanup(client.CloseIdleConnections)
	}
	return client, err
}

// executeRetryFixture isolates retry and transport behavior from admission.
// This helper is compiled only in tests. Never use it for SDK admission tests.
func executeRetryFixture[T any](ctx context.Context, client *Client, operation string, payload any, allowNull bool) (*T, error) {
	var prepared json.RawMessage
	return executeWithRetry(ctx, client.retryPolicy, client.retryBudget, func(attemptCtx context.Context) (*T, error) {
		if prepared == nil {
			body, err := prepareReadPayload(payload)
			if err != nil {
				return nil, err
			}
			prepared = body
		}
		return executeInfo[T](attemptCtx, client, operation, prepared, allowNull)
	})
}
