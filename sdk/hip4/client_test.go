package hip4

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantURL string
		wantErr bool
	}{
		{
			name: "mainnet configuration",
			config: Config{
				Network: Mainnet,
			},
			wantURL: MainnetURL,
		},
		{
			name: "testnet configuration",
			config: Config{
				Network: Testnet,
			},
			wantURL: TestnetURL,
		},
		{
			name:    "missing network",
			config:  Config{},
			wantErr: true,
		},
		{
			name: "unsupported network",
			config: Config{
				Network: Network("unknown"),
			},
			wantErr: true,
		},
		{
			name: "custom endpoint",
			config: Config{
				Network: Testnet,
				BaseURL: "http://localhost:8080",
			},
			wantURL: "http://localhost:8080",
		},
		{
			name: "trailing slash normalization",
			config: Config{
				Network: Mainnet,
				BaseURL: "https://example.com/",
			},
			wantURL: "https://example.com",
		},
		{
			name: "whitespace normalization",
			config: Config{
				Network: Mainnet,
				BaseURL: " https://example.com/ ",
			},
			wantURL: "https://example.com",
		},
		{
			name: "invalid custom endpoint",
			config: Config{
				Network: Testnet,
				BaseURL: "invalid-url",
			},
			wantErr: true,
		},
		{
			name: "negative timeout",
			config: Config{
				Network: Mainnet,
				Timeout: -time.Second,
			},
			wantErr: true,
		},
		{
			name: "negative response size",
			config: Config{
				Network:         Mainnet,
				MaxResponseSize: -1,
			},
			wantErr: true,
		},
		{
			name: "endpoint with credentials",
			config: Config{
				Network: Mainnet,
				BaseURL: "https://user:pass@example.com",
			},
			wantErr: true,
		},
		{
			name: "endpoint with path",
			config: Config{
				Network: Testnet,
				BaseURL: "https://example.com/info",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(tt.config)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected initialization error")
				}

				if client != nil {
					t.Fatal("expected nil client")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if client == nil {
				t.Fatal("expected non-nil client")
			}

			if client.Network() != tt.config.Network {
				t.Fatalf(
					"network = %q, want %q",
					client.Network(),
					tt.config.Network,
				)
			}

			if client.BaseURL() != tt.wantURL {
				t.Fatalf(
					"base URL = %q, want %q",
					client.BaseURL(),
					tt.wantURL,
				)
			}

			if client.transport == nil {
				t.Fatal("transport was not initialized")
			}
		})
	}
}

func TestClientTransportIntegration(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.Method != http.MethodPost {
				t.Errorf(
					"unexpected method: %s",
					r.Method,
				)
			}

			if r.URL.Path != "/info" {
				t.Errorf(
					"unexpected path: %s",
					r.URL.Path,
				)
			}

			w.Header().Set(
				"Content-Type",
				"application/json",
			)

			_, _ = w.Write([]byte(`{"outcomes":[]}`))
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

	resp, err := client.transport.PostInfo(
		context.Background(),
		map[string]string{
			"type": "outcomeMeta",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf(
			"unexpected status: %d",
			resp.StatusCode,
		)
	}

	if string(resp.Body) != `{"outcomes":[]}` {
		t.Fatalf(
			"unexpected body: %s",
			resp.Body,
		)
	}
}

func TestClientResponseSizeConfiguration(t *testing.T) {
	const maxResponseSize = 8

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			_, _ = w.Write([]byte(`{"outcomes":[]}`))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		Network:         Testnet,
		BaseURL:         server.URL,
		MaxResponseSize: maxResponseSize,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.transport.PostInfo(
		context.Background(),
		map[string]string{
			"type": "outcomeMeta",
		},
	)

	if err == nil {
		t.Fatal("expected response size error")
	}

	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected ErrResponseTooLarge, got %v", err)
	}

	var sizeErr *ResponseTooLargeError
	if !errors.As(err, &sizeErr) {
		t.Fatalf("expected *ResponseTooLargeError, got %T", err)
	}
	if sizeErr.Limit != maxResponseSize {
		t.Fatalf("response size limit = %d, want %d", sizeErr.Limit, maxResponseSize)
	}

	if resp == nil {
		t.Fatal("expected response metadata")
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("response status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if length := resp.Header.Get("Content-Length"); length != "15" {
		t.Fatalf("Content-Length = %q, want 15", length)
	}
	if resp.Body != nil {
		t.Fatal("oversized response retained a body")
	}
}

func TestClientTimeoutConfiguration(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			select {
			case <-r.Context().Done():
			case <-time.After(500 * time.Millisecond):
			}
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		Network: Testnet,
		BaseURL: server.URL,
		Timeout: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.transport.PostInfo(
		context.Background(),
		map[string]string{
			"type": "outcomeMeta",
		},
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf(
			"expected timeout error, got %v",
			err,
		)
	}
}
