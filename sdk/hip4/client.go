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

type Network string

const (
	Mainnet Network = "mainnet"
	Testnet Network = "testnet"
)

type Config struct {
	Network         Network
	BaseURL         string
	Timeout         time.Duration
	MaxResponseSize int64

	RetryPolicy *RetryPolicy
	RetryBudget *RetryBudget
}

type Client struct {
	network   Network
	baseURL   string
	transport *transport.Client

	retryPolicy RetryPolicy
	retryBudget RetryBudget
}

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

func (c *Client) Network() Network {
	return c.network
}

func (c *Client) BaseURL() string {
	return c.baseURL
}

func (c *Client) RetryPolicy() RetryPolicy {
	return c.retryPolicy
}

func (c *Client) RetryBudget() RetryBudget {
	return c.retryBudget
}

// CloseIdleConnections releases idle HTTP connections.
//
// Active requests are not interrupted. The client
// remains usable for subsequent operations.
//
// Applications should normally reuse a long-lived
// client instead of creating one for every request.
func (c *Client) CloseIdleConnections() {
	if c == nil || c.transport == nil {
		return
	}

	c.transport.CloseIdleConnections()
}
