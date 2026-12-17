package hip4

import (
	"fmt"
	"time"
)

const (
	MainnetWSURL = "wss://api.hyperliquid.xyz/ws"
	TestnetWSURL = "wss://api.hyperliquid-testnet.xyz/ws"

	DefaultStreamConnectTimeout = 10 * time.Second
	DefaultStreamReadTimeout    = 45 * time.Second
	DefaultStreamWriteTimeout   = 5 * time.Second
	DefaultStreamMaxMessageSize = 1 << 20
)

type StreamConfig struct {
	Network        Network
	ConnectTimeout time.Duration
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	MaxMessageSize int64
}

type StreamClient struct {
	network        Network
	endpoint       string
	connectTimeout time.Duration
	readTimeout    time.Duration
	writeTimeout   time.Duration
	maxMessageSize int64
	admission      *streamAdmission
}

func NewStreamClient(cfg StreamConfig) (*StreamClient, error) {
	var endpoint string

	switch cfg.Network {
	case Mainnet:
		endpoint = MainnetWSURL
	case Testnet:
		endpoint = TestnetWSURL
	default:
		return nil, fmt.Errorf(
			"unsupported stream network: %q",
			cfg.Network,
		)
	}

	if cfg.ConnectTimeout < 0 ||
		cfg.ReadTimeout < 0 ||
		cfg.WriteTimeout < 0 ||
		cfg.MaxMessageSize < 0 {
		return nil, fmt.Errorf(
			"stream configuration values cannot be negative",
		)
	}

	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = DefaultStreamConnectTimeout
	}

	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = DefaultStreamReadTimeout
	}

	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = DefaultStreamWriteTimeout
	}

	if cfg.MaxMessageSize == 0 {
		cfg.MaxMessageSize = DefaultStreamMaxMessageSize
	}

	admission, err := getDefaultStreamAdmission()
	if err != nil {
		return nil, err
	}

	return &StreamClient{
		network:        cfg.Network,
		endpoint:       endpoint,
		connectTimeout: cfg.ConnectTimeout,
		readTimeout:    cfg.ReadTimeout,
		writeTimeout:   cfg.WriteTimeout,
		maxMessageSize: cfg.MaxMessageSize,
		admission:      admission,
	}, nil
}

func (c *StreamClient) Network() Network {
	return c.network
}

func (c *StreamClient) Endpoint() string {
	return c.endpoint
}
