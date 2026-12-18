# Native HIP-4 testnet trading milestone

The combined application now has a complete bounded native testnet prepare → owner signature → authorization → separate submit → cancel → reconcile interface at **http://127.0.0.1:3000/testnet-trading**. The implementation is approval-ready, not financially activated. Mainnet execution is unavailable. Default plan `approved:false` and its inactive time window are preserved.

## What was resolved

The proposed owner is `0x688CBa22Ff1D23Caf9d885F1b14ac19aDEf2Af52`. Native testnet `userRole`, spot/perp balances, open orders, abstraction and fee reads were captured. Role is missing, balances are zero, no orders exist. No owner replacement, private key or seed is requested.

Outcome-specific rules were recovered from the current **official testnet client**, rather than third-party libraries with conflicting defaults. Pinned module `config-B1B1SCNV.js`, SHA-256 `8f2fccef388d3746c0aba140b082801469e2e8cbf0c8a4d6f9431eda57cbc600`, synthesizes outcome `szDecimals=0`, fixes outcome price decimals to 5 (`I3`), sets the outcome minimum quote value to 1 (`EZ`) and sets buy maker/taker fees to zero (`m8`). Outcome sell fees depend on account spot rates, network feeScale and deployerFeeScale; no outcome maker rebate is offered. The observed owner's generic spot maker/taker rates are 0.0004/0.0007, but they are **not** substituted for the outcome-buy rule. Builder fees are omitted. These are official client policy and fresh API evidence, not a claim that an unperformed order already passed native matching-engine validation or a protocol-enforced fee ceiling.

The current official deployment HTML must still reference that module and its fetched bytes must match the hash at preflight. Fresh metadata must retain the exact market description, USDC quote, venue, labels, feeScale=1 and default deployerFeeScale=0. Unknown or changed rules fail closed.

The first proposal is side **1 / No** of outcome **11074**, asset **100110741**, buy **100** whole shares at **0.1 USDC**, **ALO**, maximum **10 USDC**. The observed ask is **0.47**. The backend rechecks native data immediately before dispatch. The old Yes-side candidate had no ask and is not used automatically. Only this exact envelope passes the bounded executable validator; general live trading does not become enabled.

Phantom's official [EIP-712 recipe](https://docs.phantom.com/recipes/signatures/sign-typed-data) confirms typed-data support but asks for domain/network agreement. Native Hyperliquid requires canonical Exchange/1/1337, zero verifyingContract and source b. Real installed-wallet domain acceptance remains a signature-time check, which cannot be performed before the user's required approval. A refusal aborts without changing the domain, registering agents, exporting keys or trying a different signing method. The original eight independently regenerated signing vectors remain byte-identical.

## Implementation and safety

- Fixed `https://api.hyperliquid-testnet.xyz/exchange`; no caller URL, mainnet option, HTTP proxy, redirects, pooled-connection replay, automatic retries or provider switch.
- Local operator plan pins owner, network, approval ID, outcome, side, amount, price, ALO and ≤15-minute UTC window. Browser input cannot approve, enlarge or replace it. Approved startup is restricted to the fixed loopback API address.
- Local API routes require loopback Host, exact same-origin mutation requests, a random process-scoped session token, strict bounded JSON and duplicate/unknown-field rejection. Common admission/active limits and bounded responses remain in place. No signatures are logged or persisted.
- Separate `testnet_native` records and `testnet.jsonl`, exclusive local lock, strict recovery, fsync before typed data and dispatch, monotonic nonce scope across journal records, and approval-budget enforcement across restarts. Offline journals cannot be promoted. Outstanding original orders block overlapping plans.
- Direct owner signature recovery binds the same canonical action, nonce, expiry and immutable identity. Authorization and submission are separate. Actual submission repeats preflight. A canceled/expired/replayed signature cannot create another order.
- Cancellation uses the **original cloid** with a separate reserved nonce and expiry. Native numeric oids remain exact text; browser precision never changes identity. Cancel acknowledgement remains pending until original-owner status confirms it; fills cannot decrease or disappear.
- Unknown HTTP/native results and restart-after-dispatch remain Unknown. UnknownOid and missing observations do not establish rejection. Recovery does not submit or switch providers.
- The read-only SDK uses its existing process-wide weighted budget for account-mode/role, metadata, balances, book and original-order status. No independent permissive read limiter or dynamic endpoint bypass was added. Recent fills retain their existing 121-unit admission restriction.
- Elysium remains preferred where verified. Its required deployed HIP-4 writer interface is not established by the available docs, so this exact plan uses native Hyperliquid. No Elysium ABI, agent registration or financial fallback is fabricated.

## Running and approval

Use the existing command `./scripts/start-local.sh` for fixture market browsing, or add `upstream` for live browsing. The dedicated testnet preflight always reads **actual testnet** information in either browsing mode. It never treats historical balances/books as executable collateral. The default starts a locked session; simply visiting the page or connecting a wallet does not sign or submit.

The pending plan is [config/native-testnet.pending.json](../../config/native-testnet.pending.json). Only **after explicit approval**, the operator can pass a private, reviewed approval file as the second startup argument (or `-testnet-plan` directly), with the final UTC window. No approved file is created by this milestone. Do not delete/reinitialize the durable journal to clear a blocked order.

See the [transaction and funding plan](../research/track-c/native-testnet-plan.md) for exact conditional funding instructions and the signature/order/cancel envelope. The native account needs ≥10 spendable **spot USDC**, target 11, not an EVM token or gas balance. No faucet claim or transfer has occurred. If faucet eligibility fails, do not fund mainnet just to qualify; arrange separately approved testnet-only funding.

## Verification evidence

Go tests and uncached race tests cover the existing SDK/signing/failure suites and new approval/funding/rule gates, one-order concurrency, exact identity, durable cancel nonce reservation, invalid signature, replay denial, ambiguous timeout, crash marker recovery, offline isolation, fsync failure, original cloid cancellation and racing fills. API regressions cover unapproved mutations, Origin/Host/CSRF, duplicate/unknown JSON and mainnet rejection. SDK documentation, vet, module verification and the capability registry checks remain enabled.

Frontend tests cover canonical EIP-712 schema/domain/owner/network/action/window guards; an approval-locked real API; a fully **mocked** approved wallet/order/cancel/reconcile flow; Phantom domain refusal with no fallback; explicit separate submission; original client identity; racing fills; and zero real signatures or exchange calls. Existing wallet, order, integration, interaction, responsive and accessibility tests remain present. CI includes the new testnet suite and independent vector regeneration.

Evidence is in [experiments/native-testnet](../../experiments/native-testnet), including live preflight, account balances/role, native book, official rule fingerprint, responsive screenshots and accessibility results. Observations have retrieval times; they are not immutable future quotes or cryptographic state proofs.
