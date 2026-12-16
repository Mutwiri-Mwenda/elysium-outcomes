package hip4

import (
	"fmt"
	"strings"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4/internal/transport"
)

const (
	// MainnetURL is the default Hyperliquid mainnet HTTP origin.
	MainnetURL = "https://api.hyperliquid.xyz"
	// TestnetURL is the default Hyperliquid testnet HTTP origin.
	TestnetURL = "https://api.hyperliquid-testnet.xyz"

	// DefaultTimeout is the per-HTTP-request timeout used when Config.Timeout is zero.
	DefaultTimeout = transport.DefaultTimeout
	// DefaultMaxResponseSize is the response-body byte limit used when Config.MaxResponseSize is zero.
	DefaultMaxResponseSize = transport.DefaultMaxResponseSize
)

// Network identifies the configured source namespace; it is not derived from a custom HTTP origin.
type Network string

const (
	// Mainnet selects the mainnet namespace and default origin.
	Mainnet Network = "mainnet"
	// Testnet selects the independent testnet namespace and default origin.
	Testnet Network = "testnet"
)

// Config configures a read-only Client. Zero-valued optional settings select SDK defaults; Network must be explicit. A custom BaseURL must be trusted to serve the selected network.
type Config struct {
	// Network selects the source namespace and default endpoint.
	Network Network
	// BaseURL overrides the HTTP origin for trusted deployments or fixtures; empty selects the network default.
	BaseURL string
	// Timeout bounds one HTTP request; zero selects DefaultTimeout and negative values are invalid.
	Timeout time.Duration
	// MaxResponseSize bounds one response body in bytes; zero selects DefaultMaxResponseSize.
	MaxResponseSize int64

	// RetryPolicy overrides read retry settings; nil selects DefaultRetryPolicy.
	RetryPolicy *RetryPolicy
	// RetryBudget overrides the total logical-read budget; nil selects DefaultRetryBudget.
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

// Client reuses HTTP connections and coordinated admission for concurrent read-only operations. Construct it with NewClient; it has no signing or financial-write interface.
type Client struct {
	network   Network
	baseURL   string
	transport *transport.Client

	retryPolicy RetryPolicy
	retryBudget RetryBudget

	rateLimiter *RateLimiter
}

// NewClient validates configuration and constructs a reusable read-only client. A nil RateLimiter selects the process-wide shared scope; no network request is made during construction.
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

// Network returns the configured source namespace.
func (c *Client) Network() Network {
	return c.network
}

// BaseURL returns the configured HTTP origin.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// RetryPolicy returns a copy of the immutable read-retry configuration.
func (c *Client) RetryPolicy() RetryPolicy {
	return c.retryPolicy
}

// RetryBudget returns a copy of the logical-read time budget.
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
