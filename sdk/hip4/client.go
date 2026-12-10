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
}

type Client struct {
	network   Network
	baseURL   string
	transport *transport.Client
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
		network:   cfg.Network,
		baseURL:   strings.TrimRight(baseURL, "/"),
		transport: httpTransport,
	}, nil
}

func (c *Client) Network() Network {
	return c.network
}

func (c *Client) BaseURL() string {
	return c.baseURL
}
