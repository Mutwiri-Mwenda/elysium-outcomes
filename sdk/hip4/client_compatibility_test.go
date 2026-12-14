package hip4

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

func TestClientCompatibilityUnsupportedNetwork(
	t *testing.T,
) {
	networks := []Network{
		"",
		"invalid",
		"ethereum",
		"MAINNET",
	}

	for _, network := range networks {
		t.Run(string(network), func(t *testing.T) {
			client, err := NewClient(
				Config{
					Network: network,
				},
			)

			if client != nil {
				client.CloseIdleConnections()
				t.Fatal("unsupported network returned client")
			}

			if err == nil {
				t.Fatal("expected unsupported network error")
			}

			expected := fmt.Sprintf(
				"unsupported network: %q",
				network,
			)

			if err.Error() != expected {
				t.Fatalf(
					"error contract changed: got=%q want=%q",
					err.Error(),
					expected,
				)
			}
		})
	}
}

func TestClientCompatibilityTransportError(
	t *testing.T,
) {
	tests := []struct {
		name   string
		config Config
	}{
		{
			name: "unsupported scheme",
			config: Config{
				Network: Mainnet,
				BaseURL: "ftp://example.com",
			},
		},
		{
			name: "missing hostname",
			config: Config{
				Network: Mainnet,
				BaseURL: "https://",
			},
		},
		{
			name: "unexpected path",
			config: Config{
				Network: Mainnet,
				BaseURL: "https://example.com/info",
			},
		},
		{
			name: "negative timeout",
			config: Config{
				Network: Mainnet,
				Timeout: -time.Second,
			},
		},
		{
			name: "negative response size",
			config: Config{
				Network:         Mainnet,
				MaxResponseSize: -1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			baseURL := strings.TrimSpace(
				tt.config.BaseURL,
			)

			if baseURL == "" {
				baseURL = MainnetURL
			}

			rawClient, rawErr := transport.NewClient(
				transport.Config{
					BaseURL: baseURL,
					Timeout: tt.config.Timeout,
					MaxResponseSize: tt.config.
						MaxResponseSize,
				},
			)

			if rawClient != nil {
				rawClient.CloseIdleConnections()
				t.Fatal("invalid transport configuration accepted")
			}

			if rawErr == nil {
				t.Fatal("expected transport initialization error")
			}

			client, err := NewClient(tt.config)

			if client != nil {
				client.CloseIdleConnections()
				t.Fatal("invalid configuration returned client")
			}

			if err == nil {
				t.Fatal("expected client initialization error")
			}

			expected := fmt.Sprintf(
				"initialize HIP-4 client: %s",
				rawErr.Error(),
			)

			if err.Error() != expected {
				t.Fatalf(
					"error contract changed: got=%q want=%q",
					err.Error(),
					expected,
				)
			}

			cause := errors.Unwrap(err)

			if cause == nil {
				t.Fatal("transport error wrapper was removed")
			}

			if cause.Error() != rawErr.Error() {
				t.Fatalf(
					"unexpected wrapped cause: got=%q want=%q",
					cause.Error(),
					rawErr.Error(),
				)
			}
		})
	}
}

func TestClientCompatibilityValidationPrecedence(
	t *testing.T,
) {
	invalidPolicy := DefaultRetryPolicy()
	invalidPolicy.MaxAttempts = 0

	invalidBudget := DefaultRetryBudget()
	invalidBudget.OperationTimeout = 0

	invalidLimiter := &RateLimiter{}

	tests := []struct {
		name   string
		config Config
		prefix string
	}{
		{
			name: "network before all other validation",
			config: Config{
				Network:     "invalid",
				BaseURL:     "ftp://example.com",
				RetryPolicy: &invalidPolicy,
				RetryBudget: &invalidBudget,
				RateLimiter: invalidLimiter,
			},
			prefix: "unsupported network:",
		},
		{
			name: "policy before budget and transport",
			config: Config{
				Network:     Mainnet,
				BaseURL:     "ftp://example.com",
				RetryPolicy: &invalidPolicy,
				RetryBudget: &invalidBudget,
				RateLimiter: invalidLimiter,
			},
			prefix: "invalid retry policy:",
		},
		{
			name: "budget before transport",
			config: Config{
				Network:     Mainnet,
				BaseURL:     "ftp://example.com",
				RetryBudget: &invalidBudget,
				RateLimiter: invalidLimiter,
			},
			prefix: "invalid retry budget:",
		},
		{
			name: "transport before limiter",
			config: Config{
				Network:     Mainnet,
				BaseURL:     "ftp://example.com",
				RateLimiter: invalidLimiter,
			},
			prefix: "initialize HIP-4 client:",
		},
		{
			name: "limiter after valid transport",
			config: Config{
				Network:     Mainnet,
				RateLimiter: invalidLimiter,
			},
			prefix: "invalid rate limiter:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewClient(tt.config)

			if client != nil {
				client.CloseIdleConnections()
				t.Fatal("invalid configuration returned client")
			}

			if err == nil {
				t.Fatal("expected constructor error")
			}

			if !strings.HasPrefix(
				err.Error(),
				tt.prefix,
			) {
				t.Fatalf(
					"validation precedence changed: got=%q want prefix=%q",
					err.Error(),
					tt.prefix,
				)
			}

			if tt.prefix == "invalid rate limiter:" &&
				!errors.Is(err, ErrAdmissionUnavailable) {
				t.Fatalf(
					"limiter error identity lost: %v",
					err,
				)
			}
		})
	}
}
