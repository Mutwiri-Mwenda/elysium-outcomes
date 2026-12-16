# First native HIP-4 testnet transaction plan — not authorized for execution

Prepared 16 December 2026. This document is for maintainer review only. Implementation and offline verification may proceed independently. No signature, transaction, registration, transfer, bridge, fee approval or deployment has been performed or is authorized by this document.

## Proposed immutable transaction envelope

| Field | Proposed value / condition |
| --- | --- |
| Provider/network | Direct Hyperliquid **testnet**, `https://api.hyperliquid-testnet.xyz`; Elysium write interface remains unverified |
| Owner/signer | `MAINTAINER_TESTNET_OWNER_ADDRESS`, a fresh dedicated maintainer-controlled standard EOA with an existing native testnet Core account and testnet collateral. Maintainer will supply the public address before authorization. No private key/seed requested or retained. |
| Authorization | One direct owner EIP-712 L1 action signature per order/cancel using verified `Exchange` domain and testnet source `b`; no agent or vault. Wallet compatibility must be reviewed before any request. |
| Selected market candidate | Testnet outcome **11074**, captured `template:binaryPrice`, description `perp:BTC|threshold:100000|time:20261231-0000`; quoted in USDC in the retained metadata. This is a candidate, not evidence of active trading now. |
| Outcome side | Side **0**, recorded label **template:Yes**, to be reconfirmed in fresh metadata |
| Coin/token/asset | Encoding **110740**; coin **#110740**; native outcome token **+110740**; asset **100110740**, checked with existing SDK |
| First order | Single **buy limit ALO**, candidate price **0.1**, candidate quantity **100**, exact notional **10 USDC**; reduceOnly false, grouping na, fresh random cloid from user-controlled authorization preparation |
| Maximum order notional | **10 USDC testnet only**. This is an exposure cap, not an assertion of the native minimum. If constraints require more, abort and amend/re-authorize the plan. |
| Executable constraints | Tick/lot/size decimals/minimum are still unverified for HIP-4. Before any signing, obtain official outcome-specific evidence or authorize a separately bounded native validation experiment; do not infer them from generic spot rules or book values. The current code always blocks live executable validation. |
| Price guard | Check candidate price is a valid tick and safely below the current best ask for ALO. Empty or stale book cannot justify an immediately executable order. No price change, IOC fallback, market replacement or quantity increase without new review. |
| Builder fee | **0**; builder field omitted; no builder-fee approval |
| Native trading fee cap | Proposed maximum **0.01 USDC**, only if documented/tested applicable charges fit that cap. No exchange payload hard fee ceiling is established; a prospective enforceable guarantee cannot be claimed. If the maintainer requires a protocol-enforced fee ceiling that the interface cannot provide, abort. |
| Gas | Direct HyperCore Exchange API order/cancel has no EVM transaction in this plan; **0 HYPE EVM gas budget**; no bridging/deployment/funding transaction is included |
| Nonce | Current unix milliseconds, strictly monotonic within exclusively owned signer journal; verify no competing signer sessions/native clients. Order and cancel use different nonces. |
| Expiry | Hash and submit explicit expiresAfter, proposed 120 seconds after preparation; never more than app's five-minute bound. Expiry only prevents late acceptance, not cancellation of an already resting order. |
| Time window | One maintainer-approved 15-minute test window, exact UTC start/end to be filled immediately before authorization; do not treat this draft as perpetual permission |

Outcome 11074 is selected from the recorded testnet metadata, not an arbitrary spot market or copied mainnet asset. Its current lifecycle, side labels, quote token, precision and order eligibility must be reconfirmed. If it has settled, disappears, changes constraints or cannot safely support the test, abort and present a new concrete market/envelope. Fixture test wallet addresses and signing-vector keys must **never** be used or funded for this plan.

## Execution and evidence sequence after a separate explicit approval

1. Review the final public owner address, exact market/side/asset, order constraints, fee assumptions, caps and UTC window. Obtain native account role/identity, collateral/outcome balance snapshots, current metadata/book and proof of testnet endpoint/domain. No funding action is bundled.
2. Close the code activation gate in a separately reviewed change: add an explicitly authorized public testnet one-shot transport, executable constraints and wallet compatibility; keep mainnet disabled. This checkpoint's loopback fixture transport cannot execute the plan.
3. Prepare one sealed order, display complete authorization fields and fees, reserve a fresh cloid/nonce and acquire one owner signature only after approval. Persist identity and dispatch marker before the single request. Capture request action/hash/nonce/expiry and sanitized response; keep signatures out of committed artifacts/logs.
4. Query `orderStatus` using the **owner address and original cloid**, then correlate the native oid and exact coin/side/price/original/remaining quantities. Query open orders as corroboration. ALO resting acceptance is the first target; a definitive native rejection is recorded as rejection, never silently edited/retried.
5. Prepare a separately authorized cancel of the same asset/oid or cloid with fresh nonce/expiry and one direct-owner signature. Submit once. A cancel acknowledgement stays pending until authoritative terminal status; preserve any racing fill.
6. On timeout, lost response, 429, outage or crash, retain Unknown and query the same provider/account/cloid. Never resubmit the order or switch to Elysium. UnknownOid and missing recent fills are not proof of failure. Unresolved ambiguity ends the experiment and requires review.
7. If a fill occurred, record owner quote/outcome balances, holds, oid/tid, exact quantities and fees. Use a single shared explicitly reviewed admission scope if recent fills are needed; default SDK budget refuses the 121-unit reservation. Deduplicate fills and disclose the bounded window. Do not infer a fill from balance movement alone.
8. Demonstrate independent access by viewing/cancelling the same native order through a maintainer-controlled native testnet interface while the app is stopped. This authorizes no additional order or transfer. Direct native account control must be shown; app signatures alone are not proof of noncustody.
9. Settlement observation is a later read-only continuation if an owned eligible market naturally settles; preserve exact quote credits and rounding. A controlled immediately executable/partial-fill order, fee-attribution order, synthetic resolution, split/merge or manipulation is **outside** this first resting-order/cancel plan and needs a separate envelope and approval.

Expected reviewable evidence: pinned implementation SHA; filled approval envelope; network/domain/owner; metadata and book UTC times; exact prepared action/hash/nonce/cloid/expiry (no retained signatures); raw native response and queried oid; status/open-order/fill snapshots with request scope/times; before/after balances/holds; independent access evidence; exact fees and reconciliation outcome; aborted/unknown states explicitly retained.

Abort before or during the experiment on wrong endpoint/domain/owner/asset, missing official executable constraints, stale market/account observations, inaccessible native account, insufficient authorized testnet collateral, unexpected signature scope, excess size/fee requirement, conflicting nonce activity, poisoned/corrupt journal, ambiguous outcome, uncontrolled partial fills, unexpected fee recipient, or any request to transfer assets/register an agent/deploy/bridge. Do not delete recovery evidence to clear an uncertain operation.

## Authorization requested only after prerequisites close

The concrete proposal is **one testnet ALO buy up to 10 USDC and one cancellation**, with zero builder fee and no EVM gas expenditure, using the maintainer-supplied EOA and a freshly reviewed UTC window. It is **not executable yet**: owner address, HIP-4-specific rules, wallet compatibility, fee assurance and the reviewed public testnet transport must close first. A general “proceed” for this offline checkpoint does not authorize those financial steps. Present the completed envelope for explicit transaction authorization at that boundary.
