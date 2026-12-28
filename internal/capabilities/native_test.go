package capabilities

import (
	"github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"
	"testing"
)

func TestDecemberEvidenceDoesNotAuthorize(t *testing.T) {
	for _, tc := range []struct {
		network            hip4.Network
		read, write, lanes string
	}{
		{hip4.Mainnet, Documented, Unsupported, Unsupported},
		{hip4.Testnet, RuntimeVerified, Alpha, RuntimeVerified},
	} {
		r := ForNetwork(tc.network)
		m := r.Native.Interfaces
		if m["outcomeStatus"] != tc.read || m["lanes"] != tc.lanes || m["mergeQuestion"] != tc.write || m["revenueSharing"] != Unsupported || r.Execution != "disabled" {
			t.Fatal(tc.network, m)
		}
		for _, op := range r.Operations {
			if op.Enabled && (op.Provider == nil || *op.Provider != "hyperliquid") {
				t.Fatal(op)
			}
			if op.Operation == "orderSubmission" && (op.Enabled || op.Elysium != tc.write) {
				t.Fatal(op)
			}
		}
	}
}
