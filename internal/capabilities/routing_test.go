package capabilities

import (
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"testing"
	"time"
)

func TestReadRoutingClosedPolicy(t *testing.T) {
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	for _, network := range []hip4.Network{hip4.Mainnet, hip4.Testnet} {
		s, err := SelectRead(network, "prices", true, now, now, time.Second)
		if err != nil || s.Network != network || s.Provider != "hyperliquid" || s.FallbackReason == "" || s.Trust == "" {
			t.Fatal(s, err)
		}
	}
	for _, tc := range []struct {
		network   hip4.Network
		op        string
		available bool
		at        time.Time
	}{
		{"unknown", "prices", true, now}, {hip4.Mainnet, "orderSubmission", true, now}, {hip4.Testnet, "prices", false, now}, {hip4.Testnet, "prices", true, now.Add(-2 * time.Second)}, {hip4.Testnet, "prices", true, now.Add(time.Second)},
	} {
		if _, err := SelectRead(tc.network, tc.op, tc.available, tc.at, now, time.Second); err == nil {
			t.Fatal(tc)
		}
	}
}
