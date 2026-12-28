# Track C continuation and approval checkpoint

Observed 16 December 2026 UTC. This supplements the research at `15a6d721cdcd555c88176b15e620d79adbf7eccf`, rather than replacing its historical captures. No financial execution capability is enabled.

## Repository provenance

The supplied checkout was on main `dc1451d506100c116bafd56a0a3c853401547113`, with uncommitted copies of SDK, frontend and Track C work. The checkpoint objects were initially absent locally. A read-only remote query followed by `git fetch origin` established:

| Remote branch | Tip |
| --- | --- |
| main | dc1451d506100c116bafd56a0a3c853401547113 |
| track-a/hip4-market-data | 4a75a85d47c25461b5163aa7498d2256a602024a |
| track-b/frontend | b08aa08df6ddbefcbe8c4068cebf5275774217af |
| track-c/protocol-integration | 15a6d721cdcd555c88176b15e620d79adbf7eccf |

Both Track A and Track B are ancestors of the Track C tip, verified with `git merge-base --is-ancestor`. Research continues on `track-c/protocol-verification` in `/private/tmp/elysium-track-c-verification`, based on that remote Track C tip. The original checkout remains on main; no source copies were staged or overwritten. New RPC captures from the initial verification attempt were copied into this worktree. The earlier README's clean-branch statement describes the original checkpoint, not the state of the supplied main checkout.

## Refreshed deployment evidence

Archive: `experiments/track-c/reverification-2026-12-16/`, relative to the repository root. Exact RPC requests, raw response bodies, observed times, hashes and block identifiers are in `rpc-curl.json`. Five sequential read-only requests were made per network with no retry: chain ID, latest/safe/finalized headers, and gas price. No selector probing or state-changing call was made.

| Network | Chain ID | Sample latest block | Gas price, wei |
| --- | --- | --- | --- |
| Elysium testnet | 99801 / 0x185d9 | 0x22db295 | 100000000 |
| Elysium mainnet | 99901 / 0x1863d | 0x18aea23 | 500100000 |

Expected: the documented chain IDs and well-formed public RPC observations. Actual: all ten calls returned HTTP 200, matching response identity and JSON-RPC result fields. These samples establish endpoint connectivity and identity, not precompile activation, throughput, keeper availability, or settlement finality. Safe/finalized tags are the endpoint's reports; their financial meaning is not independently established by querying them.

The sandbox initially could not resolve the endpoints. Repeating the same bounded probe with network approval succeeded. This was a local access restriction and is not evidence of protocol downtime.

Fresh copies of all six supplied Elysium pages, their final URLs and SHA-256 hashes are archived under `docs/`. Derived `.txt` files omit scripts and styles for review; HTML bytes remain authoritative capture artifacts. Hash changes between captures can reflect rendering nonces and are not by themselves a protocol upgrade.

| Source | Publisher date / network scope | Current interpretation |
| --- | --- | --- |
| [Network configuration](https://testnet.elysium.kinetiq.xyz/docs/connecting-to-elysium) | Visible 9 Nov 2026; both networks | Chain IDs match RPC. HYPE gas and HyperEVM settlement are documented. |
| [Market data](https://testnet.elysium.kinetiq.xyz/docs/hypercore-market-data) | Visible 13 Dec 2026 | EL1Read categories and sequencer attestation described; no HIP-4 call was established. |
| [EL1Read quickstart](https://testnet.elysium.kinetiq.xyz/docs/el1read) | Capture time; redirects to overview | No usable ABI or address in this response; deployment remains unverified. |
| [Writer](https://testnet.elysium.kinetiq.xyz/docs/trading-on-hypercore-from-elysium) | Visible 3 Nov 2026; structured UTC modification 2 Nov 23:54 | Future ArbOS activation, keeper and agent model described. Neither a date estimate nor present-tense prose proves activation. |
| [Contract inventory](https://testnet.elysium.kinetiq.xyz/docs/contract-addresses) | Captured in `protocol/`; per-entry network scope applies | No verified HIP-4 reader/writer deployment pair. Bridge addresses cannot substitute for writer addresses. |
| [Bridging](https://testnet.elysium.kinetiq.xyz/docs/token-bridging-on-elysium) | Visible 11 Dec 2026 | Generic asset routes establish no HIP-4 mapping. No bridge is needed for selected native Core ownership. |

EL1Read and EL1Write inventories in evidence.md remain incomplete for address, ABI, asset units, gas, error encoding and activation. A documented HIP-4 vector and those interface details are prerequisites to an `eth_call`; there is no sound bounded experiment to substitute for a missing interface. Do not treat this as proof that Elysium cannot support HIP-4.

## Hyperliquid execution evidence and remaining limits

The official [asset identifiers](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids) explicitly connect outcomes to native order/cancel identifiers. Generic `/exchange` support plus the documented outcome namespace makes direct execution a credible fallback candidate. It does not establish a successful order for a particular market. Live writes remain disabled on both networks.

The [exchange specification](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/exchange-endpoint) documents `order`, `cancel` and `cancelByCloid`. Order fields include asset `a`, direction `b`, exact string price `p`, size `s`, reduce-only `r`, order type `t` and optional 128-bit client identifier `c`. `Alo`, `Ioc` and `Gtc` are candidates; trigger orders, reduce-only outcomes and split/merge/negate actions are outside the initial execution scope. A marketable IOC must retain a user-signed price ceiling/floor.

The order envelope includes nonce, signature and applicable optional owner/expiry fields. Their exact serialization and domain must come from a verified signer integration and vectors, never a hand-inferred signature format. Expiry prevents future acceptance where supported; it does not cancel an already resting order. Stale-expiry rejection also has a documented address-rate cost. Inspect per-order results even when the action-level response succeeds.

The [tick/lot page](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/tick-and-lot-size) supplies generic spot/perp rules. This checkpoint does not establish HIP-4-specific size decimals, valid price ticks, minimum notional, rounding or every accepted order policy. Do not infer executable precision from visible book prices, the SDK decimal type, or spot similarity. These remain protocol evidence dependencies before write activation.

The [Info API](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint) supplies candidate `orderStatus`, `openOrders` and fills reads. Query the owner account, not an agent address. The [rate-limit specification](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits) assigns `orderStatus` weight 2 and generic documented Info operations weight 20 unless separately listed. Fills and historical orders carry response-size surcharges. New readers must share upstream admission; the existing live recentTrades restriction is unchanged. No new status/fill reader was enabled here.

The fresh SDK capture is `hyperliquid-observations.json`. It performs at most metadata plus one book per network with one attempt per operation. SDK-normalized book responses are identified as such; metadata retains the SDK's raw JSON. These are time-separated observations and do not prove an execution lifecycle or synchronized Elysium equivalence.

## Revenue and network scope

The [HIP-4 deployer page](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions) is explicitly headed **Testnet-only**. Its outcome buy-side builder-fee exception cannot alone establish mainnet support. This qualifies the earlier revenue matrix and evidence.md's unqualified HIP-4 builder statements. The machine-readable registry now classifies mainnet HIP-4 builder fees as Unverified, and testnet as documented but untested. Both remain disabled.

The [general builder page](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes) requires a main-wallet fee approval, builder account eligibility and Standard account abstraction. It describes fill-level fees, cap revocation and claim/reporting mechanisms. General spot limits cannot establish an outcome-specific mainnet cap. Approval, actual quote-token charges, recipient attribution, partial fills and claim availability need network-specific tests. Best-effort charging is not guaranteed revenue.

Elysium incentives remain a documented collective allocation without a verified application entitlement or payout schedule. No fee contract, collateral escrow or separate token is justified.

## Settlement scope and exceptions

The [HIP-4 overview](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets) documents automatic quote conversion and shared complementary liquidity. Native owner accounts therefore remain the preferred settlement destination. No application redemption or Elysium payout transaction is proposed.

The testnet-only deployer specification permits fractional standalone settlement but constrains question outcomes to binary settlement; it also describes fallback handling and the current `settleQuestion2` variant. Preserve historical reports as observed even when current deployment rules differ. Do not generalize those testnet deployment rules to all mainnet or historical exceptional markets. Quote-denominated credit precision, dust rounding, exceptional cancellation and practical settlement balance verification remain open. Complement arithmetic in the SDK alone does not prove actual credited units.

## Authorization decisions proposed for Phase 3

Use direct user-controlled wallet authorization for the first execution prototype, with an explicit signature per action. Do not automatically create agents or approve fees on wallet connection. Backend components receive no private keys. The exact signer/library and network domain must pass compatibility review before exposure to a wallet. Elysium keeper authorization remains conditional on a published binding interface and a separate permission review.

The [nonce and agent specification](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/nonces-and-api-wallets) tracks nonce history per signer. Subaccounts sharing a signer share that nonce stream. Pruning can make old agent signatures replayable; never recycle a revoked/expired agent address. Session-only nonce counters cannot guarantee coordination with another browser or native venue. Use unique monotonic nonces within the verified native time window and expose native nonce rejection without automatic financial resubmission.

For a single-process prototype, propose an append-only local intent/observation journal with exclusive process ownership, restrictive permissions and crash recovery. Store immutable provider/network/owner/order identity before dispatch; signatures stay out of logs and durable records. This is application recovery metadata, never a user asset ledger. A durable dispatch marker followed by a crash produces Unknown, not another POST. A cross-process or multi-instance service requires a separately reviewed coordination model.

```mermaid
flowchart LR
  U[User wallet] -->|explicit per-action signature| B[Bound native Core owner and network]
  B -->|one submission| H[Hyperliquid exchange]
  H -->|native order and fills| O[User HyperCore balances]
  H -->|native status| R[Reconciliation on original provider]
  J[Durable application intent journal] --> R
```

```mermaid
flowchart LR
  U[User wallet] -->|approved contract intent| E[Elysium contract]
  E --> W[Verified writer binding required]
  U -->|separate native agent approval| K[Keeper signer]
  W --> K
  K --> H[User HyperCore account]
  H --> R[Native status and balances]
  R -->|correlated callback if verified| E
```

The second diagram is a conditional documented design, not a deployed path. A callback or L2 receipt cannot independently prove the user's final fill. The first path also stays disabled pending protocol and authorization gates.

## Hackathon and architecture decision

The organizer-linked guide was freshly retrieved and retained as `protocol/hackathon-guide.md` with hash and timestamp. It confirms registration/team changes close and building starts 21 January 2027 05:00 UTC; submissions close 5 February 2027 04:59 UTC. A main-track deployment, behavior-changing precompile use, sponsor bounty, source/build-window evidence and demo are required. Existing work must be identified. Full legal eligibility and hybrid interpretation still need organizer confirmation; no outreach was made. The current read-only application cannot yet demonstrate the required Elysium behavior.

Architecture B remains the practical proposal. A remains preferred after native capabilities are verified. C and D add unsupported asset and settlement responsibilities. Direct Hyperliquid is a fallback/control, not satisfaction of the Elysium-native objective. No financial Solidity contract is justified at this checkpoint. Missing Elysium interfaces block only the affected operations; native execution verification and independent read-side work can proceed under their own gates.

## Concrete next implementation scope and approval boundary

Approve ADR 0002 together with the following Phase 3 scope:

1. Expose a read-only, network-qualified capability endpoint and matching provider/fixture/freshness disclosures in the existing UI.
2. Add exact execution-input validation and a separate execution lifecycle module with immutable bindings and deterministic failure simulations; unsupported submission stays disabled.
3. Implement and crash-test the single-process local intent journal and original-provider reconciliation policy. Verify shared admission before adding fixed-weight status reads.
4. Prepare a reviewed direct-wallet signing adapter only after HIP-4 precision and signing evidence closes its gates. No agent enrollment, fee approval, signature request or signed submission in this approval scope.
5. Add bounded read caching/coalescing and operational safeguards without rebuilding the SDK or frontend.

This approval request comes from the user's Phase 3 instruction, **“After the required approval”**, and the architecture/security boundaries in Processes C6, C11 and C16. It does not authorize transactions, deployments, bridging, main integration or live trading. Their plans remain in implementation-plan.md and require named accounts, budgets, markets and separate explicit approval.

## Validation and evidence limitations

The checkpoint report records actual commands and outcomes. Protocol docs reached through the web tool are research observations; Python archive attempts returned 403 for Hyperliquid and TAIKAI pages, recorded without presenting them as successful captures. The guide and Elysium contract inventory were archived successfully. Web-tool extracts are retained separately and are not byte-for-byte origin responses. Page modification dates not supplied by the publisher remain unknown; capture time is not a publication date.

Acceptance gates A, B, C, D and F retain the pending transaction/ownership/settlement requirements in capability-matrix.md. Gate E has refreshed chain identity evidence, but no verified HIP-4 native callable interface. No completion percentage, financial readiness, revenue receipt or hackathon eligibility is claimed.
