# Track C protocol integration checkpoint

Current native execution engineering: [offline adapter specification](native-execution-spec.md), [first transaction plan](native-testnet-plan.md), and [delivery report](native-execution-delivery.md). These supplement the acceptance audit. Live trading remains disabled.

Approved implementation checkpoint: [Phase 3 capabilities, read safeguards and simulated execution recovery](phase3-implementation.md). This supersedes earlier statements that runtime capability disclosure and recovery tests are only planned. Financial execution, signing and fee collection remain disabled.

Continuation: [16 December re-verification and concrete Phase 3 approval scope](reverification-2026-12-16.md). The current review branch is `track-c/protocol-verification`, based on remote Track C `15a6d72`; the paragraph below records the original checkpoint provenance. See [checkpoint validation](checkpoint-verification.md) for new evidence, commands and limitations.

Track C starts from Track B b08aa08, which includes Track A 4a75a85. The working tree was clean before this branch. Shared main contains independent uncommitted source copies and remains untouched by integration. The dedicated branch is track-c/protocol-integration.

This checkpoint covers the authorized research and architecture phases and reproducible read-only verification tools. Financial execution requires the next approval gate in the supplied Track C sequence. Elysium is evaluated first for every operation. Existing Hyperliquid reads remain the selected working path while Elysium HIP-4 interfaces remain unverified.

## Deliverable index

| Requested artifacts | Location |
|---|---|
| 1 Executive summary (summary.md), 4 compatibility, 6 provider selection, 26 gates, 29 roadmap, 30 blockers | capability-matrix.md |
| 2 official evidence, 3 deployment, 8 EL1Read, 9 EL1Write/CoreWriter, 10 native exchange interfaces, 23 experiments | evidence.md and experiments/track-c |
| 5 capability registry | capabilities.json and tools/track-c/validate_registry.py |
| 7 fallback plan, 11 wallet model, 12 agent/keeper model, 13 lifecycle, 14 reconciliation, 15 ownership diagrams, 16 settlement, 18 contracts | execution-design.md |
| 17 revenue, 27 hackathon | revenue-and-hackathon.md |
| 19 backend, 20 frontend, 21 threats, 22 invariants, 24 transaction plan, 28 migration | implementation-plan.md |
| 25 architecture record | ../../adr/0002-elysium-first-hybrid.md |

Historical research is retained. The prior ten-day-old precompile probe tested a conventional HyperEVM oracle entry point and cannot establish the availability of a different Elysium interface. Current observations supplement that evidence. The previously unresolved revenue question now has documented HIP-4 builder-code support, with actual attribution still awaiting approved transaction tests.

Read-only tools can be run with Python 3 and Go 1.26.12. Documentation capture uses the system TLS verifier. If local Python certificates are missing, set SSL_CERT_FILE to the operating-system bundle. RPC capture uses curl because the public edge rejected the Python HTTP transport while curl returned valid chain IDs. No signature, private key, wallet registration, financial transaction, bridge call or contract deployment is part of these tools.

The machine-readable registry is an audited research inventory. It does not alter application routing. Enabled entries refer only to existing SDK read capabilities. Documentation evidence alone cannot enable a write. The application cannot submit orders at this checkpoint.
