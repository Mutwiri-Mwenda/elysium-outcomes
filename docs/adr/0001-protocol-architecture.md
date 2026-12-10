# ADR-0001: Protocol Architecture

Date: 2026-12-10

Status: Proposed - conditional on protocol verification

## Context

The product provides fully onchain predictions
mirroring Hyperliquid HIP-4 outcomes on Elysium.

HyperCore remains the authoritative source of
original market definitions and settlement.

The application must remain noncustodial.

## Alternatives

A. Native HyperCore execution.

B. Elysium native interoperability.

C. Independently collateralized outcome mirroring.

## Decision

Prefer Architecture B, conditional on verification
of the required protocol capabilities.

Architecture A remains a research baseline.

Architecture C remains a conditional fallback,
subject to technical and economic feasibility.

## Verified capabilities

- HIP-4 market discovery.
- Outcome asset encoding.
- Order book retrieval.
- Recent trade retrieval.
- Native outcome balance retrieval.
- Historical settlement retrieval.
- Elysium testnet RPC connectivity.
- Block retrieval and RPC finality tags.

## Unresolved dependencies

- Native HyperCore read and write integration.
- HIP-4 liquidity interoperability.
- Outcome asset bridging.
- Authenticated cross-chain settlement.
- Automated revenue attribution and distribution.

## Consequences

Independent HIP-4 SDK development may proceed.

Do not implement speculative protocol interfaces.

Do not deploy financial contracts until required
protocol dependencies are verified.

Do not introduce a centralized balance ledger,
proprietary token or independent exchange.

Production deployment requires independent
security review and legal clearance.

## Review triggers

Revisit this decision when:

- Official integration addresses and ABIs are published.
- Kinetiq confirms HIP-4 interoperability.
- Authenticated settlement becomes verifiable.
- End-to-end testnet execution becomes possible.
