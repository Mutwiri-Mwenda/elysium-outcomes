package hip4

import (
	"fmt"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

const (
	MainnetURL = "https://api.hyperliquid.xyz"
	TestnetURL = "https://api.hyperliquid-testnet.xyz"

	DefaultTimeout         = transport.DefaultTimeout
	DefaultMaxResponseSize = transport.DefaultMaxResponseSize
)

// Network identifies the configured Hyperliquid network.
type Network string

const (
	Mainnet Network = "mainnet"
	Testnet Network = "testnet"
)

// Config defines the configuration of a HIP-4 client.
//
// Nil retry configuration pointers select SDK defaults.
// Explicitly supplied configurations must be valid.
type Config struct {
	Network         Network
	BaseURL         string
	Timeout         time.Duration
	MaxResponseSize int64

	RetryPolicy *RetryPolicy
	RetryBudget *RetryBudget
}

// Client provides access to HIP-4 read operations.
//
// A successfully initialized Client may be shared
// across concurrent goroutines.
type Client struct {
	network   Network
	baseURL   string
	transport *transport.Client

	retryPolicy RetryPolicy
	retryBudget RetryBudget
}

// NewClient constructs a configured HIP-4 client.
//
// Network selection is explicit. Custom endpoints
// are supported but are not independently verified.
func NewClient(cfg Config) (*Client, error) {
	var defaultURL string

	switch cfg.Network {
	case Mainnet:
		defaultURL = MainnetURL

	case Testnet:
		defaultURL = TestnetURL

	default:
		return nil, fmt.Errorf(
			"unsupported network: %q",
			cfg.Network,
		)
	}

	baseURL := strings.TrimSpace(cfg.BaseURL)

	if baseURL == "" {
		baseURL = defaultURL
	}

	policy := DefaultRetryPolicy()

	if cfg.RetryPolicy != nil {
		policy = *cfg.RetryPolicy
	}

	if err := policy.Validate(); err != nil {
		return nil, fmt.Errorf(
			"invalid retry policy: %w",
			err,
		)
	}

	budget := DefaultRetryBudget()

	if cfg.RetryBudget != nil {
		budget = *cfg.RetryBudget
	}

	if err := budget.Validate(); err != nil {
		return nil, fmt.Errorf(
			"invalid retry budget: %w",
			err,
		)
	}

	httpTransport, err := transport.NewClient(
		transport.Config{
			BaseURL:         baseURL,
			Timeout:         cfg.Timeout,
			MaxResponseSize: cfg.MaxResponseSize,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"initialize HIP-4 client: %w",
			err,
		)
	}

	return &Client{
		network:     cfg.Network,
		baseURL:     strings.TrimRight(baseURL, "/"),
		transport:   httpTransport,
		retryPolicy: policy,
		retryBudget: budget,
	}, nil
}

// Network returns the configured network.
func (c *Client) Network() Network {
	return c.network
}

// BaseURL returns the configured API endpoint.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// RetryPolicy returns a copy of the client's retry policy.
func (c *Client) RetryPolicy() RetryPolicy {
	return c.retryPolicy
}

// RetryBudget returns a copy of the client's retry budget.
func (c *Client) RetryBudget() RetryBudget {
	return c.retryBudget
}
