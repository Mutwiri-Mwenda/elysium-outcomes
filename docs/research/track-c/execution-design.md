# Authorization, ownership and execution design

This is a reviewable proposal for Phase 3 approval. No signing or order endpoint is enabled by this checkpoint. Use the existing read-only SDK as the observation boundary and a separate execution package for writes once approved. Do not send writes through executeReadInfo or automatic read retry policies.

## Provider binding and authorization

Before showing a signature request, determine provider, network, native owner account, asset encoding, exact side, direction, order type, price, size, client identifier, fee recipient/cap and expiry. Present that complete binding in the confirmation UI. Validate again at submission. Any modification requires a new authorization. An application session alone establishes no trading permission.

For direct Hyperliquid, prefer a user-controlled signer with official SDK-compatible serialization. The backend never receives the private key. A trade-only agent is an optional separate approval and key-lifecycle decision. Trade-only access can place damaging trades even when withdrawals are excluded. The keeper model requires a verified writer/account binding and a user-approved native HyperCore agent. An EVM connection proves neither an authorized Core agent nor a deposit-wallet linkage.

Main-wallet agent revocation and independent trading access must be exercised on testnet before enabling the feature. A named test account must already have authorized collateral on the correct Core network. Agent expiry, nonce namespace and revocation semantics must match the selected official interface. Avoid sharing one agent nonce stream between unsynchronized browser sessions. Approval for a builder fee is distinct from authorization to submit an order.

```mermaid
flowchart LR
  U[User controlled wallet] -->|explicit native authorization| A[HyperCore owner account]
  U -->|optional trade-only permission| K[User-controlled agent or approved keeper]
  E[Elysium user contract] -->|documented intent after verification| W[ElysiumCoreWriter]
  W --> K
  K -->|native signed order| A
  A -->|native fills and token balances| C[HyperCore state]
  C -->|status and balances| R[Read-only application observation]
```

A managed signer service and a user-run agent have materially different trust and operational properties. Select one only after reviewing provider permission scope, revocation, uptime, key responsibility and fee conditions. No automatic enrollment in a managed keeper is proposed.

## Durable execution identity

Record the execution intent before any outbound submission. Minimum immutable fields are provider, chain/network, owner, signer identity, outcome/side/asset, canonical exact order fields, client order ID, authorization hash, creation/expiry, nonce and fee authorization. Native oid and transaction identifiers are observations appended later. This record tracks application requests and is separate from authoritative native financial balances.

For a single-instance testnet prototype, an atomic local store can suffice after crash-recovery tests. A multi-instance production service needs coordinated ownership and durable uniqueness. Storage technology selection is deferred until deployment topology and account concurrency are approved. No PostgreSQL, Redis or broker is introduced by the research checkpoint.

| Application state | Enter only with | Next action |
|---|---|---|
| Draft | Local input | Validate exact units and registry capability |
| Awaiting authorization | Provider/account/order binding frozen | Show full user confirmation |
| Authorized | Matching valid signature or verified agent authority | Persist immutable identity and pre-dispatch state |
| Submitting | Durable dispatch marker | One network submission |
| Unknown | Timeout, disconnect or ambiguous result | Query original authoritative provider only |
| Pending native acceptance | Verified Elysium inclusion or keeper acknowledgement | Await native order evidence |
| Open | Authoritative native status with matching oid/cloid/account | Observe fills or accept cancellation request |
| Partially filled | Native evidence establishes executed and remaining quantity | Preserve cumulative fills and remaining order separately |
| Filled | Native fill completion and reconciliation | Observe native balances; allow independent account access |
| Cancellation pending | User-authorized cancel dispatched for bound order | Reconcile until native cancel or fill outcome |
| Cancelled | Native terminal cancellation evidence | Retain executed fills |
| Rejected | Definitive native rejection | Retain reason and identity; new intent needs explicit user action |
| Expired | Authoritative expiry or proven pre-dispatch expiry | Establish absence of live native order before terminal display |

A response field indicating success can acknowledge an action while individual order entries are rejected. Parse per-order status. A cloid supports correlation, not a blanket exactly-once guarantee. If a process crashes after dispatch, recovery starts in Unknown. No timer or failed status query automatically resubmits the order. Simultaneous cancel/fill callbacks require monotonic accumulated filled quantity and terminal reconciliation.

## Reconciliation protocol

1. Load the immutable binding and inspect the native transaction and client order identifiers on the original provider.
2. Validate owner, asset and network on every status observation. Reject mismatched or malformed responses without changing financial state.
3. Correlate oid and cloid when available. A not-found observation remains unknown if visibility or retention can explain absence.
4. Incorporate native order state and authoritative fill evidence. Do not use book movement, UI estimates or balance deltas alone as a fill.
5. Query balances independently with observation time. They can reflect unrelated user activity.
6. Deduplicate callbacks by the documented intent identity. Keep raw provider evidence and an append-only observation log.
7. Escalate unresolved ambiguity to user-visible recovery. Offer links to the native venue and revocation instructions.

Fill ingestion stays disabled until its response-dependent request weight is safely handled. Fixed-weight order status may support a narrow initial cancellation/open-order flow, but actual partial fills require a verified source. Websocket subscription design and retention are a separate operational review, not a rate-limit bypass.

## Collateral and settlement

```mermaid
flowchart TD
  HC[User native HyperCore collateral] --> O[Native order and holds]
  O --> T[Native outcome tokens in user account]
  T --> S[HyperCore settlement]
  S --> Q[Quote-token proceeds in native account]
  A[Application] -.->|observes| O
  A -.->|observes| S
  EL[Elysium HYPE gas] --> I[Optional verified Elysium intent]
  I -.->|authorized agent action| O
```

The documented native lifecycle converts the complementary outcome sides using s and 1−s in the quote token. A user with native Core positions may rely on native settlement without an independent Elysium payout contract. HTTP settledOutcome records explain what was reported and preserve absent reports. Actual owner credits, fractional units and exceptional lifecycle behavior require approved testnet balance evidence. Grouped-question and fallback constraints must follow official deployment rules rather than inferred UI labels.

Elysium-native collateral or issued positions would require separate conservation, denomination, authenticated resolution and redemption guarantees. That architecture is outside the selected proposal. ERC-20 bridge documentation establishes no HIP-4 token mapping. No bridge is needed merely to display or control a native Core account. HYPE used for optional L2 gas is separate from the account's trading collateral.

## Contract decision

No contract is required for the existing public observations or a direct native Hyperliquid order. A future Elysium intent contract is justified only when an activated writer supports a documented capability and onchain constraints add user value. Candidate responsibilities are explicit authorization, price/size/expiry enforcement, replay protection, writer binding and idempotent callback accounting. It should hold no trading collateral. A documented callback gas escrow may hold a bounded HYPE budget, subject to a separate approval and refund review. Contract state, upgrade authority and callback failure paths require a reviewed ABI and tests before Solidity implementation.
