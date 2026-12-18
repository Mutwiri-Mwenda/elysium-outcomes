package hip4

import (
	"testing"
	"time"
)

func TestNewStreamClientDefaults(t *testing.T) {
	tests := []struct {
		network  Network
		endpoint string
	}{
		{Mainnet, MainnetWSURL},
		{Testnet, TestnetWSURL},
	}

	for _, tt := range tests {
		t.Run(string(tt.network), func(t *testing.T) {
			client, err := NewStreamClient(StreamConfig{
				Network: tt.network,
			})
			if err != nil {
				t.Fatal(err)
			}

			if client.Network() != tt.network ||
				client.Endpoint() != tt.endpoint {
				t.Fatal("incorrect network configuration")
			}

			if client.connectTimeout != DefaultStreamConnectTimeout ||
				client.readTimeout != DefaultStreamReadTimeout ||
				client.writeTimeout != DefaultStreamWriteTimeout ||
				client.maxMessageSize != DefaultStreamMaxMessageSize {
				t.Fatal("incorrect default configuration")
			}
		})
	}
}

func TestNewStreamClientCustomConfig(t *testing.T) {
	cfg := StreamConfig{
		Network:        Testnet,
		ConnectTimeout: 3 * time.Second,
		ReadTimeout:    20 * time.Second,
		WriteTimeout:   2 * time.Second,
		MaxMessageSize: 65536,
	}

	client, err := NewStreamClient(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if client.connectTimeout != cfg.ConnectTimeout ||
		client.readTimeout != cfg.ReadTimeout ||
		client.writeTimeout != cfg.WriteTimeout ||
		client.maxMessageSize != cfg.MaxMessageSize {
		t.Fatal("custom configuration was not preserved")
	}
}

func TestNewStreamClientInvalidConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  StreamConfig
	}{
		{"missing network", StreamConfig{}},
		{"unsupported network", StreamConfig{Network: Network("unknown")}},
		{"negative connect timeout", StreamConfig{Network: Testnet, ConnectTimeout: -time.Second}},
		{"negative read timeout", StreamConfig{Network: Testnet, ReadTimeout: -time.Second}},
		{"negative write timeout", StreamConfig{Network: Testnet, WriteTimeout: -time.Second}},
		{"negative message size", StreamConfig{Network: Testnet, MaxMessageSize: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := NewStreamClient(tt.cfg)
			if err == nil {
				t.Fatal("expected configuration error")
			}
			if client != nil {
				t.Fatal("invalid configuration returned a client")
			}
		})
	}
}
