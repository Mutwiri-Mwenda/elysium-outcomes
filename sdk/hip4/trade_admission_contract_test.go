package hip4

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRecentTradesCannotBypassReadAdmission(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()
	client := newAdmittedTestClient(t, server, DefaultRateLimitConfig(), 2)
	payload := struct {
		Type string `json:"type"`
		Coin Coin   `json:"coin"`
	}{OperationRecentTrades, "#14911"}

	for _, tc := range []struct {
		operation string
		want      error
	}{{OperationRecentTrades, ErrDynamicEndpointWeight}, {OperationL2Book, ErrOperationMismatch}} {
		result, err := executeReadInfo[[]OutcomeTrade](context.Background(), client, tc.operation, payload, false)
		if !errors.Is(err, tc.want) || result != nil {
			t.Fatalf("operation %q returned %v, %v", tc.operation, result, err)
		}
	}
	snapshot := requireAdmissionSnapshot(t, client.RateLimiter().controller)
	if calls.Load() != 0 || snapshot.Tokens != DefaultBurstWeight {
		t.Fatalf("rejected requests reached HTTP or consumed weight: calls=%d tokens=%v", calls.Load(), snapshot.Tokens)
	}
	requireAdmittedClientClean(t, client)
}
