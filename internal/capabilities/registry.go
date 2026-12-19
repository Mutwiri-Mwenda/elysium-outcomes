// Package capabilities defines the closed application policy, not protocol availability.
package capabilities

import "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"

const Version = "2026-12-19.track-j.1"

type Capability struct {
	Operation   string  `json:"operation"`
	Enabled     bool    `json:"enabled"`
	Provider    *string `json:"provider"`
	Elysium     string  `json:"elysiumStatus"`
	Hyperliquid string  `json:"hyperliquidStatus"`
	Blocker     string  `json:"blocker,omitempty"`
}

type NativeEvidence struct {
	Status         string `json:"status"`
	ObservedAt     string `json:"observedAt"`
	ChainID        uint64 `json:"chainId"`
	BlockNumber    string `json:"blockNumber"`
	BlockHash      string `json:"blockHash"`
	ReadStatus     string `json:"readStatus"`
	WriteStatus    string `json:"writeStatus"`
	FallbackReason string `json:"fallbackReason"`
}

type Registry struct {
	Native       *NativeEvidence `json:"native,omitempty"`
	Version      string          `json:"version"`
	Network      hip4.Network    `json:"network"`
	EvidenceDate string          `json:"evidenceDate"`
	Evidence     string          `json:"evidence"`
	Execution    string          `json:"execution"`
	Operations   []Capability    `json:"operations"`
}

// ForNetwork cannot enable writes through configuration or research data.
// An invalid network returns no capabilities.
func ForNetwork(network hip4.Network) Registry {
	r := Registry{Version: Version, Network: network, EvidenceDate: "2026-12-19", Evidence: "docs/research/elysium-precompile-verification.md", Execution: "disabled", Operations: []Capability{}}
	if network != hip4.Mainnet && network != hip4.Testnet {
		return r
	}
	r.Native = &NativeEvidence{Status: "Historical RPC connectivity observation; not a live health check", ReadStatus: "Reported general EL1Read; HIP-4 unverified", WriteStatus: "Reported keeper writer; HIP-4 unverified", FallbackReason: "Official HIP-4 ABI, address, units and live compatibility evidence unavailable."}
	if network == hip4.Testnet {
		r.Native.ObservedAt = "2026-12-19T06:52:46.816790Z"
		r.Native.ChainID = 99801
		r.Native.BlockNumber = "0x23514e2"
		r.Native.BlockHash = "0xf7b0f3102ae6a1b5f7c88bb3dde70b472bf19363c9339325b5d139a5ca7eda1e"
	} else {
		r.Native.ObservedAt = "2026-12-19T06:52:48.118643Z"
		r.Native.ChainID = 99901
		r.Native.BlockNumber = "0x1a5a988"
		r.Native.BlockHash = "0xe07947ed47aad7d0dbba9996e08ecfca13652d2fa548cc068cdd0f1a7507011e"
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
			blocker = "General trading is disabled. A bounded native testnet session is implemented for outcome 11074 side 1, pending funding and explicit authorization."
		case "orderCancellation":
			blocker = "Bounded testnet cancellation by original client identity is implemented; the approval gate remains closed."
		case "orderStatus":
			blocker = "Native status readers are implemented; public application status integration remains disabled pending native testnet verification."
		case "executionReconciliation":
			blocker = "Durable bounded-testnet reconciliation is implemented; public general execution is not enabled."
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
