# First native HIP-4 testnet transaction plan — awaiting explicit approval

Updated 17 December 2026 from PR #4. This is a concrete review envelope, not authorization to sign, fund or submit. No real signature, faucet claim, transfer, registration, order or cancellation has been performed.

## Proposed immutable scope

| Field | Exact proposed value |
| --- | --- |
| Owner / direct signer | Phantom Ethereum `0x688CBa22Ff1D23Caf9d885F1b14ac19aDEf2Af52`; canonical binding `0x688cba22ff1d23caf9d885f1b14ac19adef2af52` |
| Provider / network | Hyperliquid **testnet**, fixed `https://api.hyperliquid-testnet.xyz/exchange`. Elysium is preferred per verified operation; its required outcome writer interface is unverified, so this native test uses Hyperliquid. Mainnet transport cannot be selected. |
| Approval ID | `hip4-first-20261217`; exactly one order for this ID across page/process restarts |
| Market | Outcome **11074**, `template:binaryPrice`, `perp:BTC\|threshold:100000\|time:20261231-0000`, venue `ar`, quote **USDC** |
| Selected outcome | Side **1**, `template:No`; encoding **110741**, coin **#110741**, token **+110741**, asset **100110741** |
| First order | One **buy**, limit **0.1 USDC**, quantity **100 whole shares**, **ALO**, reduceOnly false, grouping na |
| Maximum notional | **10 testnet USDC**, exact; no repricing, IOC fallback, quantity increase, market replacement or second order |
| Constraints | Official testnet client policy: price **0.00001** grid, lot **1 whole share**, minimum **1 quote token**. Candidate notional 10 also exceeds the generic 10-quote spot minimum. These values are specifically derived from the official outcome implementation, not inferred from generic spot rules or book increments. |
| Native fee / builder | Official outcome buy maker/taker rates **0**; builder field omitted, application fee **0**. This is the verified client policy, not a protocol-enforced fee ceiling. Sell orders and builder approval are outside scope. |
| Price guard | Fresh No-side best ask was **0.47 USDC**; 0.1 is non-crossing at that observation. Fresh metadata, account and book plus the current pinned official-client rule module are rechecked immediately before dispatch. Missing/stale/crossing quotes abort. ALO is enforced natively too; a rejection is never repriced or retried. |
| Identity / nonce | Server-generated random 128-bit cloid. Owner/network/asset/side/direction/price/quantity/TIF/approval ID are immutable. Monotonic nonce and complete action/digest commitment are fsynced **before** typed data is exposed. No competing signer sessions are permitted. |
| Signing | Canonical `Exchange / 1 / chainId 1337 / zero verifyingContract`, `Agent(source=b, connectionId=actionHash)`. No agent registration, vault, subaccount, personal_sign or chain/domain substitution. |
| Expiry / window | Each signature expires after at most **120 seconds**, capped by the approved session end. A final exact UTC start/end, at most **15 minutes**, must be set after funding and approval. The committed pending file has no active window and `approved:false`. Expiry does not cancel a resting order. |
| Cancellation | One separately signed **cancelByCloid**, original asset **100110741** and original cloid, with a fresh durably reserved nonce/expiry. Large native oids are retained as strings and never rounded through JavaScript. Cancellation acknowledgement stays pending until authoritative native status confirms it; racing fills remain recorded. |
| Gas | No EVM transaction or HYPE gas is needed for native order/cancel API calls. No bridge, deployment, agent or fee-approval transaction is included. |

The previous Side 0 candidate had no ask. Side 1 was selected for this new, unapproved envelope because its book has a concrete 0.47 ask, supporting a bounded post-only preflight. This is a reviewed change of candidate before authorization, not an automatic execution fallback.

## Current account and funding

Read-only native testnet observations report `userRole=missing`, empty spot balances, zero perpetual account value and no open orders. The supplied address is the proposed owner; no private key, seed or generated replacement owner is used.

Before signing, the native account must exist with **at least 10 spendable spot USDC**, after holds, in standard/default account mode. Target **11 spot USDC** for the first test. The engine's outcome-buy fee is expected to be zero; the extra unit is an operational reserve, not permission to increase the order.

After separate **funding approval**, use these exact routes:

1. Open the official **https://app.hyperliquid-testnet.xyz/drip**. Verify the testnet hostname and connect the same Phantom **Ethereum** account. Do not use its Solana address, Enable Trading/API-agent registration, or any mainnet site.
2. The official faucet offers **1,000 mock USDC**. Clicking Claim is a funding action (`claimDrip`), even though its wire endpoint is `/info`; it has **not** been called by this work. The public faucet documentation states prior mainnet deposit eligibility. If refused, stop; **do not deposit real mainnet funds to unlock it**. An already-funded testnet participant can instead provide native testnet USDC, with the received amount and any account-creation fee reviewed separately.
3. Check the official testnet Portfolio. If the faucet credit is in **Perps**, use its internal **Perps → Spot** transfer for **11 USDC**, to the same owner. This transfer is a separate funding authorization, not part of the order/cancel signature. If spot already holds at least 10 usable USDC, no transfer is required. Reject agent-registration, builder-fee, external EVM-transfer, bridge or withdrawal requests.
4. Return to `/testnet-trading` and click **Check testnet account**. The backend must report role `user`, mode `default`/`standard`, and spendable native spot USDC ≥10. Only the actual read result closes funding readiness. Ethereum/Arbitrum/Solana USDC balances or HyperEVM gas balances do not fund this native order.

No faucet, internal transfer or donor transfer has been requested or submitted. Exact faucet eligibility and credited balance class cannot be confirmed without the separately approved funding step; the app handles either class explicitly and never transfers automatically.

## Phantom compatibility boundary

Phantom's current official recipe supports EIP-712 via its injected EVM provider but tells applications to switch to the typed-data domain's network. Hyperliquid's native domain uses **1337**, independent of the connected wallet chain. Actual acceptance by this installed Phantom cannot honestly be certified without a real, explicitly approved signature.

The implementation performs `eth_accounts` checks before/after one `eth_signTypedData_v4`, validates the full canonical domain/schema/action/binding/expiry, and verifies recovered direct ownership on the backend. Unsupported-domain refusal aborts without network switching, domain rewriting, personal_sign fallback, key export or agent registration. Unit/native-vector and mocked browser tests pass. A successful real first signature, verified by the backend **before a separate Submit click**, is the live compatibility confirmation; it is not claimed as already performed.

## Post-approval execution sequence

1. Complete separately approved testnet funding, confirm the account and exact fresh market snapshot, and obtain explicit approval for this order/cancellation and a final UTC window. Review the private local approval file against this envelope. Do not edit the pending file to authorized before approval.
2. The operator loads the bounded approved plan into the loopback backend. The general capability registry and mainnet stay disabled. The pending/default application cannot expose an executable authorization.
3. Select Testnet and connect the proposed account. **Prepare bounded testnet order** rechecks native metadata/fees/quote, live book, collateral/account mode and the current official-client fingerprint, then durably reserves the cloid, nonce, expiry and action/digest before returning typed data.
4. **Sign order** requests one canonical owner signature only after approval and a click. Backend authorization recovers the proposed owner and freezes the existing commitment. It sends no exchange request. **Submit signed order** is a separate click, performs fresh preflight and fsyncs dispatch before exactly one fixed-origin HTTP request.
5. On resting acceptance, **Prepare cancellation** reserves another nonce and the original cloid. **Sign cancellation** and **Submit cancellation** are separate. **Reconcile original order** checks native owner/network/cloid/coin/side/oid/price/original/remaining quantities and records cumulative fills and terminal cancellation.
6. Any timeout, 429, 5xx, malformed response, failed persistence or process crash retains ambiguity. Never resubmit or replace the order, change providers, reset the journal or clear an uncertain operation. UnknownOid is not proof of rejection. Restore the original record and reconcile it.

The POSIX journal is distinct `testnet.jsonl`, mode-separated from offline fixtures, exclusively locked and fsynced. Pending authorization and cancellation commitments survive restart. Signatures remain only in page memory and request processing, never in logs/journal/committed artifacts. Account/chain/network changes discard in-memory signatures; page reload cannot submit. The code contains no funding, bridge, withdrawal, agent or builder-approval action.

## Approval gate and evidence

Review [implementation and verification](../../integration/native-testnet-trading.md), [pending plan](../../../config/native-testnet.pending.json), [account/market observations](../../../experiments/native-testnet), and the running `/testnet-trading` page. The order transport is implemented and tested, but **no real signature or financial action has occurred**.

The next approval boundary is **testnet-only funding and confirmation of canonical Phantom signing**. An actual order/cancellation additionally requires the final funded preflight and exact UTC window. Mainnet execution remains disabled throughout.
