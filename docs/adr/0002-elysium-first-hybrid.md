# ADR 0002 — Elysium-first hybrid native outcome integration

Status accepted for the bounded Phase 3 implementation on 16 December 2026, following maintainer approval of the concrete scope in the continuation report. Financial transactions, signing activation, deployments, bridging and main integration remain outside this approval. The original proposal is retained below; [Phase 3 implementation status](../research/track-c/phase3-implementation.md) distinguishes implemented safeguards from pending protocol verification.

## Context

The current application is a read-only HIP-4 client on Track B, built on the audited Track A SDK. Elysium documents planned native read and keeper-write functionality. The retrieved EL1Read quickstart redirects to an overview, and the contract inventory supplies no HIP-4 reader/writer address and ABI. Network RPC connectivity alone cannot establish financial support. Direct Hyperliquid supplies verified public reads and documented native order and settlement primitives. This supplements ADR 0001's earlier feasibility assessment.

## Candidate assessment

| Architecture | Alignment and custody | Liquidity/settlement | Recovery and cost | Decision |
|---|---|---|---|---|
| A Elysium-first native | Closest to intended product if writer binds user's native Core account | Native Core books and settlement, with sequencer/keeper trust | Asynchronous cross-chain reconciliation; deployed ABI still needed | Preferred future state after verification |
| B Elysium-first hybrid | Native account ownership with operation-specific provider disclosure | Existing native liquidity and native settlement | Additional provider binding and recovery, incremental adoption | Proposed practical path |
| C Elysium positions plus interoperability | Requires Elysium asset issuance/collateral and authorized bridge mapping | Authenticated settlement and redemption become critical | More conservation and payout-contract risk | Not justified by current ownership requirements |
| D Independent mirror exchange | Diverges from native infrastructure objective | Separate collateral/liquidity/resolution | Largest financial and operational scope | Rejected within current scope |
| Direct H research baseline | Useful native execution control but limited Elysium alignment | Native Core paths | Simplest execution comparison | Comparison/fallback only |

## Decision proposal

Select verified Elysium capabilities per operation where their trust and latency are suitable. Otherwise use verified Hyperliquid equivalents. Keep ordinary frontend observation reads on the existing SDK path unless a native call adds value. Hold all financial writes disabled until per-network protocol behavior, authorization, precision, nonce ownership and reconciliation are approved and verified. Preserve native ownership. Do not add independent liquidity, synthetic positions or payout contracts.

Provider selection freezes before authorization. Existing pending orders retain their original provider through cancellation and recovery. No timeout or provider outage triggers a second submission or automatic cross-provider switch. Successful Elysium inclusion and successful native execution are distinct observations.

## Consequences and approval scope

The proposal preserves the existing UI and read pipeline. It requires a dedicated future execution package, versioned capability evidence, immutable intent identity and durable dispatch/reconciliation records. Agent/key responsibility, persistence topology and testnet financial limits require maintainer decisions. Revenue uses documented builder-code behavior only after user approval and attribution tests. Hackathon eligibility needs meaningful deployed Elysium behavior and sponsor selection.

Approval of this ADR authorizes a separately reviewable Phase 3 implementation plan. It does not authorize financial transactions, agent registration, deployments, bridging or main integration. Each transaction plan records accounts, limits, expected outcomes and rollback/revocation before approval.

## Track J verification, 19 December 2026

[Current evidence](../research/elysium-precompile-verification.md) verifies RPC identity and standard ArbSys version inspection on both networks (Nitro ArbOS 61). EL1Read quickstart still redirects to the overview, and no usable official HIP-4 reader/writer interface was established. Bounded read-only RPC infrastructure is implemented independently; it does not activate native HIP-4. Operation-specific read policy retains direct Hyperliquid with explicit fallback provenance. Existing execution provider binding and public write gates remain in force. [Compatibility matrix](../research/elysium-hip4-compatibility.md) records the exact blockers for a meaningful contract.
