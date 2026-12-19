package capabilities

import (
	"errors"
	"time"

	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
)

var ErrUnavailable = errors.New("operation unavailable under verified capability policy")

type ReadSelection struct {
	Provider       string       `json:"provider"`
	Network        hip4.Network `json:"network"`
	Operation      string       `json:"operation"`
	FallbackReason string       `json:"fallbackReason"`
	Trust          string       `json:"trust"`
}

// SelectRead applies the closed registry to one observation. It cannot select
// execution or migrate an authorized intent. Availability and freshness belong
// to the original observation, not the time it was served from a cache.
// Native selection must be implemented only alongside a verified native adapter;
// caller-supplied booleans cannot establish protocol support.
func SelectRead(network hip4.Network, operation string, available bool, observedAt, now time.Time, maxAge time.Duration) (ReadSelection, error) {
	if !available || maxAge <= 0 || observedAt.IsZero() || now.IsZero() || observedAt.After(now) || now.Sub(observedAt) > maxAge {
		return ReadSelection{}, ErrUnavailable
	}
	return ReadPolicy(network, operation)
}

// ReadPolicy selects the configured adapter before a new read. It does not
// attest availability or source freshness; SelectRead additionally checks an observation.
func ReadPolicy(network hip4.Network, operation string) (ReadSelection, error) {
	// The WebSocket snapshot is a side-specific price read. REST recentTrades stays closed.
	if operation == "marketActivity" {
		s, err := ReadPolicy(network, "prices")
		if err != nil {
			return ReadSelection{}, err
		}
		s.Operation = operation
		return s, nil
	}
	switch operation {
	case "marketDiscovery", "marketMetadata", "groupedQuestions", "orderBooks", "prices", "liquidityAnalytics", "accountBalances", "outcomeBalances", "positionOwnership", "settlementReporting":
	default:
		return ReadSelection{}, ErrUnavailable
	}
	for _, op := range ForNetwork(network).Operations {
		if op.Operation == operation && op.Enabled && op.Provider != nil && *op.Provider == "hyperliquid" {
			return ReadSelection{"hyperliquid", network, operation, "Elysium HIP-4 interface and live compatibility remain unverified.", "Hyperliquid HTTP/WebSocket observation; no independent state proof."}, nil
		}
	}
	return ReadSelection{}, ErrUnavailable
}
