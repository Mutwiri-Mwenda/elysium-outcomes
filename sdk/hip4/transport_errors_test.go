package hip4

import (
	"context"
	"encoding/json"
	"errors"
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
