package hip4

import (
	"fmt"
	"time"
)

const (
	// MainnetWSURL is the official mainnet public WebSocket endpoint.
	MainnetWSURL = "wss://api.hyperliquid.xyz/ws"
	// TestnetWSURL is the official testnet public WebSocket endpoint.
	TestnetWSURL = "wss://api.hyperliquid-testnet.xyz/ws"

	// DefaultStreamConnectTimeout bounds a WebSocket handshake.
	DefaultStreamConnectTimeout = 10 * time.Second
	// DefaultStreamReadTimeout bounds waiting for the next upstream message.
	DefaultStreamReadTimeout = 45 * time.Second
	// DefaultStreamWriteTimeout bounds an upstream WebSocket write.
	DefaultStreamWriteTimeout = 5 * time.Second
	// DefaultStreamMaxMessageSize bounds an upstream message to one MiB.
	DefaultStreamMaxMessageSize = 1 << 20
)

// StreamConfig configures a public, read-only WebSocket client; zero limits select defaults.
type StreamConfig struct {
	// Network identifies the source network.
	Network Network
	// ConnectTimeout bounds the connection handshake.
	ConnectTimeout time.Duration
	// ReadTimeout bounds an upstream read.
	ReadTimeout time.Duration
	// WriteTimeout bounds an upstream write.
	WriteTimeout time.Duration
	// MaxMessageSize bounds an upstream message in bytes.
	MaxMessageSize int64
}

// StreamClient reads public market data using process-shared admission; it never signs or submits orders.
type StreamClient struct {
	network        Network
	endpoint       string
	connectTimeout time.Duration
	readTimeout    time.Duration
	writeTimeout   time.Duration
	maxMessageSize int64
	admission      *streamAdmission
}

// NewStreamClient validates configuration without opening a connection.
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

// Network identifies the source network.
func (c *StreamClient) Network() Network {
	return c.network
}

// Endpoint returns the official WebSocket endpoint.
func (c *StreamClient) Endpoint() string {
	return c.endpoint
}
