// Package capabilities defines the closed application policy, not protocol availability.
package capabilities

import "github.com/Mutwiri-Mwenda/elysium-outcomes/sdk/hip4"

const Version = "2026-12-28.track-j.4"

type Capability struct {
	Operation   string  `json:"operation"`
	Enabled     bool    `json:"enabled"`
	Provider    *string `json:"provider"`
	Elysium     string  `json:"elysiumStatus"`
	Hyperliquid string  `json:"hyperliquidStatus"`
	Blocker     string  `json:"blocker,omitempty"`
}

// Evidence describes individual interfaces, independently of application enablement.
const (
	Documented      = "Documented"
	RuntimeVerified = "Runtime Verified"
	Alpha           = "Alpha"
	Unsupported     = "Unsupported"
)

type NativeEvidence struct {
	PreferredReads []string          `json:"preferredReads"`
	Interfaces     map[string]string `json:"interfaces"`
	Status         string            `json:"status"`
	ObservedAt     string            `json:"observedAt"`
	ChainID        uint64            `json:"chainId"`
	BlockNumber    string            `json:"blockNumber"`
	BlockHash      string            `json:"blockHash"`
	ReadStatus     string            `json:"readStatus"`
	WriteStatus    string            `json:"writeStatus"`
	FallbackReason string            `json:"fallbackReason"`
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
	r := Registry{Version: Version, Network: network, EvidenceDate: "2026-12-28", Evidence: "docs/integration/track-j-native-el1read.md", Execution: "disabled", Operations: []Capability{}}
	if network != hip4.Mainnet && network != hip4.Testnet {
		return r
	}
	r.Native = &NativeEvidence{Status: "Historical RPC connectivity observation; not a live health check", Interfaces: make(map[string]string)}
	n := r.Native
	n.PreferredReads = []string{}
	read, write := Documented, Unsupported
	n.ReadStatus = "Documented HIP-4 reads returned empty bytes on mainnet."
	n.WriteStatus = "Unsupported on mainnet. No lane registry response."
	n.FallbackReason = "No usable native response or validated application adapter."
	if network == hip4.Testnet {
		read, write = RuntimeVerified, Alpha
		n.ReadStatus = "Runtime Verified for sampled HIP-4 reads. Populated balances and zero settlement matched. Fills and orders remain gated."
		n.WriteStatus = "Alpha. Lane registry observed. Execution untested."
		n.FallbackReason = "Use direct Hyperliquid on stale, invalid, incomplete or unavailable previews."
	}
	for _, key := range []string{"status", "coreBlock", "l1BlockNumber", "outcomeStatus", "spotBalance", "spotPx", "bbo", "l2BookInfo", "l2Book", "userFillsInfo", "userFills", "openOrders"} {
		n.Interfaces[key] = read
	}
	for _, key := range []string{"limitOrder", "cancelByOid", "cancelByCloid", "splitOutcome", "mergeOutcome", "mergeQuestion", "negateOutcome"} {
		n.Interfaces[key] = write
	}
	n.Interfaces["lanes"] = Unsupported
	n.Interfaces["revenueSharing"] = Unsupported
	if network == hip4.Testnet {
		n.ObservedAt = "2026-12-28T18:14:33.642645Z"
		n.Interfaces["lanes"] = RuntimeVerified
		n.PreferredReads = []string{"orderBooks", "outcomeBalances", "settlementReporting"}
		n.ChainID = 99801
		n.BlockNumber = "0x24fe345"
		n.BlockHash = "0x1c26eefb4e074ca03671b9b5285fd50e30777f281ee7dc7c22c6c41b6290b739"
	} else {
		n.ObservedAt = "2026-12-28T18:14:33.115606Z"
		n.ChainID = 99901
		n.BlockNumber = "0x1f4ebd3"
		n.BlockHash = "0x1a0d0affbc75dea747711ceb9dc5a0553de9c634bd401203e556fae4e8bfcf9b"
	}
	provider := "hyperliquid"
	for _, op := range []string{"marketDiscovery", "marketMetadata", "groupedQuestions", "orderBooks", "prices", "liquidityAnalytics", "accountBalances", "outcomeBalances", "positionOwnership", "settlementReporting"} {
		native := Unsupported
		switch op {
		case "orderBooks", "prices", "outcomeBalances":
			native = read
		case "settlementReporting":
			native = read
		case "accountBalances":
			native = Documented
		}
		r.Operations = append(r.Operations, Capability{op, true, &provider, native, "Partially verified", ""})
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
		native := Unsupported
		switch op {
		case "orderSubmission", "orderCancellation":
			native = write
		case "orderStatus", "ecosystemIncentives":
			native = Documented
		}
		r.Operations = append(r.Operations, Capability{op, false, nil, native, status, blocker})
	}
	return r
}
