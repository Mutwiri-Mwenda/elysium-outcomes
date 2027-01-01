# Track U — Account continuity and trader incentives

## Public account flow

In Portfolio, enter the existing Hyperliquid address or select **Use connected wallet** after granting address access. Neither path requires a new account, transfer, signature or approval. The wallet shortcut expires on wallet revision. An independently entered address remains a public lookup. The selected network and address scope every query. Nothing imports into the execution journal.

Hyperliquid [Info](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/info-endpoint) defines the address and role contract. Use the actual user or subaccount. Agent, vault and unknown roles are unsupported for continuity. A missing role means no account reported on this network. No role, balance or wallet connection authenticates an owner. Public observations can still be inspected.

All new routes are bodyless GETs under `/api/balances/{owner}/` with explicit `?network=testnet` or `?network=mainnet`. They inherit no-store, cancellation and network checks. Fixtures omit live activity. Times are UTC retrieval windows or explicit source timestamps. The UI keeps separate status for balances, orders and fills.

| Route | Bounded observation |
| --- | --- |
| profile | userRole and, for supported accounts, userAbstraction. Unknown balance mode stays unavailable. |
| terms | userFees and referral, independently optional. Only selected fields leave the API. |
| link | Testnet emitter lookup. Supply the emitter separately using `&emitter=0x…`. |
| orders, fills | Existing openOrders and userFills. Recent fills cover at most 2,000 rows across assets. |
| history | userFillsByTime, unaggregated, ascending, fixed inclusive end in milliseconds. Subsequent reads use start, end and remaining. |

The [registry ABI](https://elysium.kinetiq.xyz/docs/el1write-abi-reference) defines linkOf(address) at 0x3335, selector 0x529a5e26. Check chain 99801 and [EL1Read health](https://elysium.kinetiq.xyz/docs/el1read-architecture) in the existing latest batch. Decode exactly one word with zero high 32 bits, key epoch, rotation and low 160-bit account. Compare that account to the selected Hyperliquid address. A fresh supported role and exact registry match establish only a **reported link for this emitter**. Zero, mismatch, unavailable and stale results stay distinct. The health pin is separate from registry key epoch. Calls are non-atomic. No reverse lookup, equal-address inference, agent approval, expiry check or proof of control. See [Core accounts](https://elysium.kinetiq.xyz/docs/el1write-core-accounts).

## History and performance

Hyperliquid documents 2,000 fills per response and the latest 10,000 fills across all assets. Count source rows before HIP-4 filtering. Defer the last timestamp group to the next inclusive page when a response may hit the time-range or row cap. Reject reversed or out-of-range pages, cursor drift, duplicate outcome trades and stalled cursors. Bound one import to ten requests and 10,000 source rows. A saturated timestamp or retention ceiling flags limited coverage. No automatic background import or persistent account cache. The [shared limiter](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/rate-limits-and-user-limits) reserves 121 units per fill attempt, 60 for role and 20 for each terms or mode read. Concurrent work can exhaust the request deadline. Retry manually.

[Track P](track-p-portfolio-risk.md) still governs balance matching, exact arithmetic, mark coverage and per-coin reconciliation. Refresh updates balances, metadata, role, active activity and valuations. Check terms and registry independently. Aggregate only a supported, current HIP-4 window with continuous flat-anchored fills, exact entry notional and inventory, USDC fees, explicit closed balance rows and all open positions freshly priced. Net equals realized plus unrealized after fees. Missing, duplicate or unresolved positions, unmatched fills, partial sales, limited imports or observations older than 30 seconds suppress the total. A long import can already be stale on completion. Earlier trades, transfers, cancellations, other spot assets and perps are outside this measure. No lifetime return is inferred.

[Trading fees](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/fees) distinguish outcome closing and settlement from opening. Spot maker and taker rates and the active referral discount are account observations. They do not establish a HIP-4 rate. Negative maker fees require a reported non-crossing fill to be labeled rebates. Use the native fee once, including any builder component. The [builder preview](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes) multiplies hypothetical USDC notional by tenths of a basis point divided by 100,000. Kataret adds no builder or referral change. Reported USDC referral and builder balances confer no guaranteed eligibility. No verified trader entitlement interface was found for [Elysium ecosystem incentives](https://elysium.kinetiq.xyz/docs#ecosystem-incentives).

## Verification on 2027-01-01

Read-only HTTP observations around 19:17 UTC used the repository sample address `0x0334d8effe13d4a3e3b2e0b15b0c458fa69e428a`. No private wallet was accessed.

| Probe | Mainnet | Testnet |
| --- | --- | --- |
| Role / abstraction | user / default | missing / default |
| Spot balances, open orders | 6 balances including 5 outcomes, 6 outcome orders | Both empty |
| Recent / first time-range fills | 2,000 / 2,000, both populated with outcomes | Both empty |
| Fees / referral | Fields returned | Fields returned even for missing role |
| Elysium chain / health / registry | 99901, empty bytes for both calls | 99801, healthy response, zero link for sample emitter |

Repeated inclusive time-range probes observed boundary overlap. Raw page counts are not a guarantee of unique retained coverage. A separate SDK smoke check decoded the mainnet role, fees, referral, five then-open orders and 2,000 historical fills. No populated registry link or Elysium account-wide order or fill coverage was verified live. Those lists stay on Hyperliquid. Individual testnet balance and book previews retain the existing gated EL1Read path.

Run Go tests with `go test ./...`. With the fixture stack running per AGENTS.md, run `BASE_URL=http://127.0.0.1:3106 npm run verify:portfolio` and `BASE_URL=http://127.0.0.1:3106 npm run verify:wallet` from frontend. Coverage includes exact totals and missing basis, page boundaries, shared retry debits, malformed registry words, stale and conflicting links, account isolation, address-only permission, mobile overflow and accessibility. Positive link, rebate and reconciled P&L scenarios use controlled responses.
