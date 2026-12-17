// Package capabilities defines the closed application policy, not protocol availability.
package capabilities

import "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"

const Version = "2026-12-16.native-offline.1"

type Capability struct {
	Operation   string  `json:"operation"`
	Enabled     bool    `json:"enabled"`
	Provider    *string `json:"provider"`
	Elysium     string  `json:"elysiumStatus"`
	Hyperliquid string  `json:"hyperliquidStatus"`
	Blocker     string  `json:"blocker,omitempty"`
}

type Registry struct {
	Version      string       `json:"version"`
	Network      hip4.Network `json:"network"`
	EvidenceDate string       `json:"evidenceDate"`
	Evidence     string       `json:"evidence"`
	Execution    string       `json:"execution"`
	Operations   []Capability `json:"operations"`
}

// ForNetwork cannot enable writes through configuration or research data.
// An invalid network returns no capabilities.
func ForNetwork(network hip4.Network) Registry {
	r := Registry{Version: Version, Network: network, EvidenceDate: "2026-12-16", Evidence: "docs/research/track-c/native-execution-spec.md", Execution: "disabled", Operations: []Capability{}}
	if network != hip4.Mainnet && network != hip4.Testnet {
		return r
	}
	provider := "hyperliquid"
	for _, op := range []string{"marketDiscovery", "marketMetadata", "groupedQuestions", "orderBooks", "prices", "liquidityAnalytics", "accountBalances", "outcomeBalances", "positionOwnership", "settlementReporting"} {
		r.Operations = append(r.Operations, Capability{op, true, &provider, "Unverified", "Partially verified", ""})
	}
	for _, op := range []string{"orderSubmission", "orderCancellation", "orderStatus", "executionReconciliation", "settlementExecution", "assetBridging", "builderFees", "ecosystemIncentives", "cryptographicStateVerification"} {
		blocker := "Not enabled: protocol, authorization and execution verification gates remain open."
		status := "Officially documented but untested"
		switch op {
		case "orderSubmission":
			blocker = "Offline native payload and signature validation is implemented; HIP-4 tick, lot, minimum and live wallet/transport gates remain open."
		case "orderCancellation":
			blocker = "Offline native cancellation is implemented; native lifecycle and live wallet/transport verification remain open."
		case "orderStatus":
			blocker = "Native status readers are implemented; public application status integration remains disabled pending native testnet verification."
		case "executionReconciliation":
			blocker = "Offline reconciliation is implemented; native lifecycle and deployment admission verification remain open."
		case "settlementExecution":
			blocker = "Native HyperCore settlement is documented; this application only observes reports."
		case "assetBridging":
			blocker = "Not required for native HyperCore ownership; HIP-4 bridge mappings are unverified."
		case "builderFees":
			blocker = "No fee approval or attribution tests; no application fee is collected."
			if network == hip4.Mainnet {
				status = "Unverified"
				blocker = "HIP-4-specific builder exception source is Testnet-only; mainnet compatibility is unverified."
			}
		case "ecosystemIncentives":
			status = "Unverified"
			blocker = "No verified application entitlement or distribution mechanism."
		case "cryptographicStateVerification":
			status = "Unverified"
			blocker = "No independent HyperCore state proof interface verified; Elysium data is sequencer-attested."
		}
		r.Operations = append(r.Operations, Capability{op, false, nil, "Unverified", status, blocker})
	}
	return r
}
