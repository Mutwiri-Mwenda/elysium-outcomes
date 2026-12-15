package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewClient(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{
			name: "valid HTTPS URL",
			config: Config{
				BaseURL: "https://api.hyperliquid.xyz",
			},
		},
		{
			name: "valid HTTP URL",
			config: Config{
				BaseURL: "http://localhost:8080",
			},
		},
		{
			name:    "empty URL",
			config:  Config{},
			wantErr: true,
		},
		{
			name: "invalid URL",
			config: Config{
				BaseURL: "://invalid",
			},
			wantErr: true,
		},
		{
			name: "unsupported scheme",
			config: Config{
				BaseURL: "ftp://example.com",
			},
			wantErr: true,
		},
		{
			name: "missing host",
			config: Config{
				BaseURL: "https://",
			},
			wantErr: true,
		},
		{
			name: "embedded credentials",
			config: Config{
				BaseURL: "https://user:password@example.com",
			},
			wantErr: true,
		},
		{
			name: "URL with query",
			config: Config{
				BaseURL: "https://example.com?key=value",
			},
			wantErr: true,
		},
		{
			name: "URL with fragment",
			config: Config{
				BaseURL: "https://example.com#fragment",
			},
			wantErr: true,
		},
		{
			name: "URL with path",
			config: Config{
				BaseURL: "https://example.com/info",
			},
			wantErr: true,
		},
		{
			name: "negative timeout",
			config: Config{
				BaseURL: "https://example.com",
				Timeout: -time.Second,
			},
			wantErr: true,
		},
		{
			name: "negative response size",
			config: Config{
				BaseURL:         "https://example.com",
				MaxResponseSize: -1,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(tt.config)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"NewClient() error = %v, wantErr = %v",
					err,
					tt.wantErr,
				)
			}

			if !tt.wantErr && client == nil {
				t.Fatal("expected non-nil client")
			}

			if tt.wantErr && client != nil {
				t.Fatal("expected nil client on error")
			}
		})
	}
}

func TestNewClientDefaults(t *testing.T) {
	client, err := NewClient(Config{
		BaseURL: "https://api.hyperliquid.xyz/",
	})
	if err != nil {
		t.Fatal(err)
	}

	if client.baseURL != "https://api.hyperliquid.xyz" {
		t.Fatalf("unexpected base URL: %s", client.baseURL)
	}

	if client.httpClient.Timeout != DefaultTimeout {
		t.Fatal("incorrect default timeout")
	}

	if client.maxResponseSize != DefaultMaxResponseSize {
		t.Fatal("incorrect default response size")
	}
}

func TestNewClientCustomConfig(t *testing.T) {
	client, err := NewClient(Config{
		BaseURL:         "https://api.hyperliquid.xyz",
		Timeout:         5 * time.Second,
		MaxResponseSize: 1024,
	})
	if err != nil {
		t.Fatal(err)
	}

	if client.httpClient.Timeout != 5*time.Second {
		t.Fatal("custom timeout not applied")
	}

	if client.maxResponseSize != 1024 {
		t.Fatal("custom response size not applied")
	}
}

func TestPostInfoSuccess(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("unexpected method: %s", r.Method)
			}

			if r.URL.Path != "/info" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}

			if r.Header.Get("Content-Type") != "application/json" {
				t.Error("incorrect content type")
			}

			if r.Header.Get("Accept") != "application/json" {
				t.Error("incorrect accept header")
			}

			var payload map[string]string

			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if payload["type"] != "outcomeMeta" {
				t.Errorf("unexpected payload: %v", payload)
			}

			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Request-ID", "test-request")

			_, _ = w.Write([]byte(`{"outcomes":[]}`))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		context.Background(),
		map[string]string{"type": "outcomeMeta"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	if string(resp.Body) != `{"outcomes":[]}` {
		t.Fatalf("unexpected body: %s", resp.Body)
	}

	if resp.Header.Get("X-Request-ID") != "test-request" {
		t.Fatal("response header missing")
	}
}

func TestPostInfoNilContext(t *testing.T) {
	client, err := NewClient(Config{
		BaseURL: "https://example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		nil,
		map[string]string{"type": "outcomeMeta"},
	)

	if err == nil {
		t.Fatal("expected nil context error")
	}

	if resp != nil {
		t.Fatal("expected nil response")
	}
}

func TestPostInfoCancelledContext(t *testing.T) {
	client, err := NewClient(Config{
		BaseURL: "https://example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = client.PostInfo(
		ctx,
		map[string]string{"type": "outcomeMeta"},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation error, got %v", err)
	}
}

func TestPostInfoTimeout(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
		Timeout: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.PostInfo(
		context.Background(),
		map[string]string{"type": "outcomeMeta"},
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestPostInfoResponseSize(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"below limit", 63, false},
		{"exact limit", 64, false},
		{"above limit", 65, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("X-Request-ID", "size-test")
					_, _ = w.Write([]byte(
						strings.Repeat("a", tt.size),
					))
				}),
			)
			defer server.Close()

			client, err := NewClient(Config{
				BaseURL:         server.URL,
				MaxResponseSize: 64,
			})
			if err != nil {
				t.Fatal(err)
			}

			resp, err := client.PostInfo(
				context.Background(),
				map[string]string{"type": "outcomeMeta"},
			)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected response size error")
				}

				if !strings.Contains(err.Error(), "exceeds maximum size") {
					t.Fatalf("unexpected error: %v", err)
				}

				requireBodyFailureMetadata(t, resp, http.StatusOK, "size-test")

				var oversized *ResponseTooLargeError
				if !errors.Is(err, ErrResponseTooLarge) ||
					!errors.As(err, &oversized) || oversized.Limit != 64 {
					t.Fatalf("unexpected size error: %v", err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if resp == nil || resp.StatusCode != http.StatusOK ||
				resp.Header.Get("X-Request-ID") != "size-test" {
				t.Fatalf("unexpected response metadata: %+v", resp)
			}

			if len(resp.Body) != tt.size {
				t.Fatalf("unexpected response size: %d", len(resp.Body))
			}
		})
	}
}

func TestPostInfoInvalidPayload(t *testing.T) {
	client, err := NewClient(Config{
		BaseURL: "https://example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.PostInfo(
		context.Background(),
		make(chan int),
	)

	if err == nil {
		t.Fatal("expected serialization error")
	}

	var target *json.UnsupportedTypeError

	if !errors.As(err, &target) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPostInfoHTTPErrorResponse(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"service unavailable"}`))
		}),
	)
	defer server.Close()

	client, err := NewClient(Config{
		BaseURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.PostInfo(
		context.Background(),
		map[string]string{"type": "outcomeMeta"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	if string(resp.Body) != `{"error":"service unavailable"}` {
		t.Fatalf("unexpected response body: %s", resp.Body)
	}
}
