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

	// RateLimiter optionally supplies an explicitly
	// shared rate-limit scope.
	//
	// A nil value selects the process-wide default.
	//
	// Clients sharing an upstream rate-limit domain
	// should reuse the same limiter.
	RateLimiter *RateLimiter
}

type Client struct {
	network   Network
	baseURL   string
	transport *transport.Client

	retryPolicy RetryPolicy
	retryBudget RetryBudget

	rateLimiter *RateLimiter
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

	rateLimiter := cfg.RateLimiter

	if rateLimiter == nil {
		rateLimiter, err = getDefaultRateLimiter()

		if err != nil {
			httpTransport.CloseIdleConnections()

			return nil, fmt.Errorf(
				"initialize default rate limiter: %w",
				err,
			)
		}
	}

	if err := rateLimiter.validate(); err != nil {
		httpTransport.CloseIdleConnections()

		return nil, fmt.Errorf(
			"invalid rate limiter: %w",
			err,
		)
	}

	return &Client{
		network:     cfg.Network,
		baseURL:     strings.TrimRight(baseURL, "/"),
		transport:   httpTransport,
		retryPolicy: policy,
		retryBudget: budget,
		rateLimiter: rateLimiter,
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

// RateLimiter returns the client's shared rate-limit
// scope.
//
// The returned limiter can be supplied to another
// client's configuration to share admission state.
func (c *Client) RateLimiter() *RateLimiter {
	if c == nil {
		return nil
	}

	return c.rateLimiter
}

// CloseIdleConnections releases idle HTTP connections.
//
// Active requests are not interrupted. The client
// remains usable for subsequent operations.
//
// Applications should normally reuse a long-lived
// client instead of creating one for every request.
//
// Closing idle connections does not reset or modify
// the shared rate limiter.
func (c *Client) CloseIdleConnections() {
	if c == nil || c.transport == nil {
		return
	}

	c.transport.CloseIdleConnections()
}
