package hip4

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExecuteInfoResponseTooLarge(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("a", 65)))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		Network:         Testnet,
		BaseURL:         server.URL,
		MaxResponseSize: 64,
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

	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected oversized response error, got %v", err)
	}

	var target *ResponseTooLargeError

	if !errors.As(err, &target) {
		t.Fatal("public SDK did not preserve typed error")
	}

	if target.Limit != 64 {
		t.Fatal("incorrect response size limit")
	}
}

func TestExecuteInfoTransportError(t *testing.T) {
	client, err := NewClient(Config{
		Network: Testnet,
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := executeInfo[testResponse](
		context.Background(),
		client,
		"outcomeMeta",
		make(chan int),
		false,
	)

	if result != nil {
		t.Fatal("expected nil result")
	}

	var target *TransportError

	if !errors.As(err, &target) {
		t.Fatalf("expected TransportError, got %v", err)
	}

	if target.Kind != TransportErrorRequest {
		t.Fatal("incorrect transport error classification")
	}

	var underlying *json.UnsupportedTypeError

	if !errors.As(err, &underlying) {
		t.Fatal("underlying serialization error was not preserved")
	}
}

func TestExecuteInfoMixedResponse(t *testing.T) {
	const body = "private response content"

	for _, tt := range []struct {
		status int
		limit  int64
		cause  error
	}{
		{http.StatusOK, 128, io.ErrUnexpectedEOF},
		{http.StatusTooManyRequests, 128, io.ErrUnexpectedEOF},
		{http.StatusTooManyRequests, 8, ErrResponseTooLarge},
		{http.StatusServiceUnavailable, 8, ErrResponseTooLarge},
	} {
		t.Run(fmt.Sprintf("%d/limit_%d", tt.status, tt.limit), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", "100")
				w.Header().Set("Retry-After", "60")
				w.Header().Set("X-Request-ID", "mixed-response")
				w.WriteHeader(tt.status)
				io.WriteString(w, body)
			}))
			defer server.Close()

			client, err := NewClient(Config{
				Network: Mainnet, BaseURL: server.URL, MaxResponseSize: tt.limit,
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := executeInfo[testResponse](context.Background(), client,
				OperationL2Book, admittedTestPayload(), true)
			if result != nil || !errors.Is(err, tt.cause) {
				t.Fatalf("result = %v, error = %v, want %v", result, err, tt.cause)
			}
			if strings.Contains(err.Error(), body) || strings.Contains(err.Error(), io.ErrUnexpectedEOF.Error()) {
				t.Fatalf("rendered error exposes body or raw cause: %v", err)
			}
			if tt.cause == ErrResponseTooLarge {
				var sizeErr *ResponseTooLargeError
				if !errors.As(err, &sizeErr) || sizeErr.Limit != tt.limit {
					t.Fatalf("size error or limit missing: %v", err)
				}
			} else {
				var transportErr *TransportError
				if !errors.As(err, &transportErr) || transportErr.Kind != TransportErrorResponse ||
					transportErr.Stage != "read response" {
					t.Fatalf("response transport error missing: %v", err)
				}
			}
			var decodeErr *DecodeError
			if errors.As(err, &decodeErr) {
				t.Fatalf("incomplete body was decoded: %v", err)
			}
			var httpErr *HTTPError
			if tt.status == http.StatusOK {
				if errors.As(err, &httpErr) {
					t.Fatalf("unexpected HTTP error for 2xx: %v", err)
				}
				return
			}
			if !errors.As(err, &httpErr) || httpErr.StatusCode != tt.status ||
				httpErr.Operation != OperationL2Book || httpErr.RequestID != "mixed-response" ||
				httpErr.RetryAfter != "60" || httpErr.Body != nil {
				t.Fatalf("unexpected HTTP error metadata: %+v", httpErr)
			}
			if errors.Is(err, ErrRateLimited) != (tt.status == http.StatusTooManyRequests) {
				t.Fatalf("unexpected rate-limit error identity: %v", err)
			}
		})
	}
}
