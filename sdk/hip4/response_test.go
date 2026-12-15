package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

type testResponse struct {
	Outcomes []int `json:"outcomes"`
}

func TestDecodeResponseSuccess(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusOK,
		Body:       []byte(`{"outcomes":[1,2,3]}`),
	}

	result, err := decodeResponse[testResponse](
		"outcomeMeta",
		resp,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result == nil {
		t.Fatal("expected non-nil result")
	}

	if len(result.Outcomes) != 3 {
		t.Fatalf("unexpected outcomes: %v", result.Outcomes)
	}

	for i, outcome := range result.Outcomes {
		if outcome != i+1 {
			t.Fatalf("unexpected outcome: %d", outcome)
		}
	}
}

func TestDecodeResponseArray(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusOK,
		Body:       []byte(`[1,2,3]`),
	}

	result, err := decodeResponse[[]int](
		"recentTrades",
		resp,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result == nil || len(*result) != 3 {
		t.Fatal("unexpected array result")
	}
}

func TestDecodeResponseEmptyArray(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusOK,
		Body:       []byte(`[]`),
	}

	result, err := decodeResponse[[]int](
		"recentTrades",
		resp,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result == nil {
		t.Fatal("empty array must not become null")
	}

	if len(*result) != 0 {
		t.Fatal("expected empty array")
	}
}

func TestDecodeResponseHTTPFailures(t *testing.T) {
	statuses := []int{
		301, 302, 400, 401, 403, 404,
		429, 500, 502, 503, 504,
	}

	for _, status := range statuses {
		t.Run(http.StatusText(status), func(t *testing.T) {
			resp := &transport.Response{
				StatusCode: status,
				Header: http.Header{
					"X-Request-Id": {"request-123"},
					"Retry-After":  {"10"},
				},
				Body: []byte(`{"error":"upstream failure"}`),
			}

			result, err := decodeResponse[testResponse](
				"outcomeMeta",
				resp,
				false,
			)

			if result != nil {
				t.Fatal("expected nil result")
			}

			var target *HTTPError

			if !errors.As(err, &target) {
				t.Fatalf("expected HTTPError, got %v", err)
			}

			if target.StatusCode != status {
				t.Fatal("incorrect status code")
			}

			if target.Operation != "outcomeMeta" {
				t.Fatal("incorrect operation")
			}

			if target.RequestID != "request-123" {
				t.Fatal("request ID not preserved")
			}

			if target.RetryAfter != "10" {
				t.Fatal("retry-after not preserved")
			}

			if string(target.Body) != string(resp.Body) {
				t.Fatal("response body not preserved")
			}

			wantRateLimited := status == 429

			if errors.Is(err, ErrRateLimited) != wantRateLimited {
				t.Fatal("incorrect rate limit classification")
			}
		})
	}
}

func TestDecodeResponseHTTPErrorPrecedence(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusServiceUnavailable,
		Body:       []byte(`null`),
	}

	result, err := decodeResponse[testResponse](
		"settledOutcome",
		resp,
		true,
	)

	if result != nil {
		t.Fatal("expected nil result")
	}

	var target *HTTPError

	if !errors.As(err, &target) {
		t.Fatalf("expected HTTPError, got %v", err)
	}
}

func TestDecodeResponseBodyIsolation(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusBadRequest,
		Body:       []byte("original body"),
	}

	_, err := decodeResponse[testResponse](
		"outcomeMeta",
		resp,
		false,
	)

	var target *HTTPError

	if !errors.As(err, &target) {
		t.Fatal("expected HTTPError")
	}

	resp.Body[0] = 'X'

	if string(target.Body) != "original body" {
		t.Fatal("HTTPError body shares mutable storage")
	}
}

func TestDecodeResponseInvalidBodies(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"whitespace only", " \n\t "},
		{"malformed JSON", `{"outcomes":`},
		{"HTML response", `<html>error</html>`},
		{"incorrect top-level type", `[]`},
		{"incorrect field type", `{"outcomes":"invalid"}`},
		{"multiple JSON documents", `{} {}`},
		{"trailing garbage", `{} invalid`},
		{"JSON string", `"unexpected"`},
		{"JSON number", `123`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &transport.Response{
				StatusCode: http.StatusOK,
				Body:       []byte(tt.body),
			}

			result, err := decodeResponse[testResponse](
				"outcomeMeta",
				resp,
				false,
			)

			if result != nil {
				t.Fatal("expected nil result")
			}

			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("expected invalid response, got %v", err)
			}

			var target *DecodeError

			if !errors.As(err, &target) {
				t.Fatal("expected DecodeError")
			}

			if target.Operation != "outcomeMeta" {
				t.Fatal("incorrect operation")
			}
		})
	}
}

func TestDecodeResponsePreservesSyntaxError(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusOK,
		Body:       []byte(`{"outcomes":`),
	}

	_, err := decodeResponse[testResponse](
		"outcomeMeta",
		resp,
		false,
	)

	var target *json.SyntaxError

	if !errors.As(err, &target) {
		t.Fatalf("expected JSON syntax error, got %v", err)
	}
}

func TestDecodeResponsePreservesTypeError(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusOK,
		Body:       []byte(`{"outcomes":"invalid"}`),
	}

	_, err := decodeResponse[testResponse](
		"outcomeMeta",
		resp,
		false,
	)

	var target *json.UnmarshalTypeError

	if !errors.As(err, &target) {
		t.Fatalf("expected JSON type error, got %v", err)
	}
}

func TestDecodeResponseNull(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		allowNull bool
	}{
		{"permitted null", "null", true},
		{"permitted whitespace null", " \nnull\t ", true},
		{"unexpected null", "null", false},
		{"unexpected whitespace null", " null ", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &transport.Response{
				StatusCode: http.StatusOK,
				Body:       []byte(tt.body),
			}

			result, err := decodeResponse[testResponse](
				"settledOutcome",
				resp,
				tt.allowNull,
			)

			if result != nil {
				t.Fatal("expected nil result")
			}

			if tt.allowNull {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}

			if !errors.Is(err, ErrUnexpectedNull) {
				t.Fatalf("expected unexpected null, got %v", err)
			}

			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatal("expected invalid response classification")
			}
		})
	}
}

func TestDecodeResponseNil(t *testing.T) {
	result, err := decodeResponse[testResponse](
		"outcomeMeta",
		nil,
		false,
	)

	if result != nil {
		t.Fatal("expected nil result")
	}

	if !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("expected invalid response, got %v", err)
	}
}

func TestExecuteInfoSuccess(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("unexpected method: %s", r.Method)
			}

			if r.URL.Path != "/info" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}

			var payload map[string]string

			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("invalid request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if payload["type"] != "outcomeMeta" {
				t.Errorf("unexpected payload: %v", payload)
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"outcomes":[1,2,3]}`))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		Network: Testnet,
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := executeInfo[testResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result == nil || len(result.Outcomes) != 3 {
		t.Fatal("unexpected decoded response")
	}
}

func TestExecuteInfoRateLimited(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		Network: Testnet,
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := executeInfo[testResponse](
		context.Background(),
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if result != nil {
		t.Fatal("expected nil result")
	}

	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("expected rate limit error, got %v", err)
	}

	var target *HTTPError

	if !errors.As(err, &target) {
		t.Fatal("expected HTTPError")
	}

	if target.RetryAfter != "5" {
		t.Fatal("retry-after not preserved")
	}
}

func TestExecuteInfoCancelledContext(t *testing.T) {
	client, err := NewClient(Config{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := executeInfo[testResponse](
		ctx,
		client,
		"outcomeMeta",
		map[string]string{"type": "outcomeMeta"},
		false,
	)

	if result != nil {
		t.Fatal("expected nil result")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestExecuteInfoUninitializedClient(t *testing.T) {
	clients := []*Client{
		nil,
		&Client{},
	}

	for _, client := range clients {
		result, err := executeInfo[testResponse](
			context.Background(),
			client,
			"outcomeMeta",
			map[string]string{"type": "outcomeMeta"},
			false,
		)

		if err == nil {
			t.Fatal("expected initialization error")
		}

		if result != nil {
			t.Fatal("expected nil result")
		}
	}
}

func TestRetryAfterResponseMetadataOwnership(t *testing.T) {
	resp := &transport.Response{
		StatusCode: http.StatusTooManyRequests,
		Header:     http.Header{"Retry-After": {"1", "672"}},
		Body:       []byte("private fixture body"),
	}
	_, err := decodeResponse[testResponse](OperationL2Book, resp, false)
	resp.Header["Retry-After"][1] = "0"
	resp.Body[0] = '?'

	var httpErr *HTTPError
	var metadata *retryAfterMetadata
	if !errors.As(err, &httpErr) || !errors.As(err, &metadata) || !errors.Is(err, ErrRateLimited) {
		t.Fatalf("HTTP or normalization metadata missing: %v", err)
	}
	if httpErr.RetryAfter != "1" || string(httpErr.Body) != "private fixture body" ||
		!slices.Equal(metadata.values, []string{"1", "672"}) {
		t.Fatalf("underlying response changed the snapshot: HTTP=%+v values=%q", httpErr, metadata.values)
	}
	if err.Error() != httpErr.Error() || strings.Contains(err.Error(), "672") ||
		strings.Contains(err.Error(), "private fixture body") {
		t.Fatalf("unexpected rendered error: %v", err)
	}

	for _, raw := range []string{"", "5", time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC).Format(http.TimeFormat), "invalid"} {
		resp.Header.Set("Retry-After", raw)
		if single, ok := newHTTPError(OperationL2Book, resp, true).(*HTTPError); !ok || single.RetryAfter != raw {
			t.Fatalf("single field changed concrete type or raw value for %q", raw)
		}
	}
}
