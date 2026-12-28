# Track O — Codex blockchain intelligence

26 December 2026 · Kataret `track-kl/trading-production` at `d376156` · Documentation and repository review only. No credentials, API queries, subscriptions or credit claims.

**Decision** — Consider a small, read-only Elysium mainnet wallet and DEX activity panel after coverage and licensing checks. Codex could explain which tokens a public address holds and which indexed pools it traded through. Keep native outcome positions, market intelligence, settlement and execution on their existing sources.

## Evidence and coverage

**Verified** means directly checked in a published interface, catalogue, term or repository file. **Reported** means a provider or organizer advertises coverage or an award. **Unsupported** means an explicit limitation or exclusion from the published support list. **Unverified** means the evidence is insufficient. These findings establish no live API performance or account entitlement.

| Capability | Classification | Evidence and boundary |
|---|---|---|
| Elysium mainnet identity | Verified | Codex lists `99901`, matching the [network guide](track-c-audit-evidence/protocol/hackathon-guide.md). HyperEVM is separately listed as `999`. [Network catalogue](https://docs.codex.io/networks) |
| Mainnet data | Reported | Codex advertises live EVM tokens, pairs, holders, balances, swaps, charts and launchpads. [Elysium API](https://docs.codex.io/networks/elysium) · [Changelog](https://docs.codex.io/changelog) |
| Elysium testnet | Unsupported | `99801` is absent from the published complete [network list](https://docs.codex.io/networks). Disable requests for this network. Never redirect them to mainnet. |
| Native HyperCore HIP-4 | Unverified | No documented mapping to native outcome IDs, side encodings, books, orders, fills, balances or settlement. Codex documents Polymarket and Kalshi prediction data. Neither those products nor HyperEVM coverage establishes HIP-4 support. [Prediction trades](https://docs.codex.io/api-reference/queries/predictiontrades) · [Kataret compatibility review](elysium-hip4-compatibility.md) |
| Current wallet holdings | Verified | `balances` takes a wallet and network filter, supports native balances and cursor pagination up to 200 per page. Native reads can lag contract receipts. Inspect `updatedAtBlock` and check RPC for current gas funds. [Balances](https://docs.codex.io/api-reference/queries/balances) |
| Historical balance snapshots | Unsupported | Past block or timestamp holdings are unavailable through [balances](https://docs.codex.io/api-reference/queries/balances). |
| Indexed wallet swap history | Verified | `getTokenEventsForMaker` returns indexed DEX events. Preserve event identity because one transaction may have multiple swap legs. [Trader dashboard](https://docs.codex.io/recipes/wallets/trader-dashboard) |
| Complete raw transaction history | Unsupported | Codex excludes raw blocks, account and transaction lookups. A swap feed omits unrelated calls and ordinary sends. [FAQ](https://docs.codex.io/extra/faq) |
| Token metadata | Verified | `token` resolves contract and network to name, symbol and decimals. Key assets by chain and address, with a separate native asset identifier. [Token query](https://docs.codex.io/api-reference/queries/token) |
| Live transfers | Verified | Growth or Enterprise exposes `onTransfersCreated` for native and fungible assets on supported networks. Filter by chain and token, sender or recipient. Network-wide access needs separate approval. [Subscription](https://docs.codex.io/api-reference/subscriptions/ontransferscreated) |
| Elysium transfer delivery | Unverified | The general EVM recipe does not establish delivery, completeness or latency for `99901`. Check representative native and token transfers before enabling. [Transfer guide](https://docs.codex.io/recipes/wallets/transfers) |
| Historical transfers and replay | Unsupported | The stream can miss messages. Reconnecting requires resubscription and leaves a gap. [Transfer guide](https://docs.codex.io/recipes/wallets/transfers) |
| Historical activity and trader analytics | Verified | `getBars` supplies candles. `filterWallets`, `detailedWalletStats` and `walletChart` support discovery, rolling stats and time series. Stats can be partial or cross-chain. Weighted-average P&L excludes sales with unknown acquisition cost. [Charts](https://docs.codex.io/recipes/charts) · [Wallet dashboard](https://docs.codex.io/recipes/wallets/trader-dashboard) · [Cost basis](https://docs.codex.io/concepts/wallet-pnl) |
| Elysium trader depth | Reported | The [Elysium page](https://docs.codex.io/networks/elysium) advertises top traders, wallet filtering, OHLCV and live price, swap and chart updates. |
| Elysium historical completeness | Unverified | Earliest indexed block, exchange coverage, wallet-specific lookback, per-chain stats availability, reorg corrections and lag require validation. Empty or stale results cannot establish zero activity. |

**Attribution rule** — A matching address, amount, timestamp, transfer or EVM transaction cannot establish a HIP-4 order, fill, owner, position, return or settlement. Require independently verified native identifiers and authoritative native evidence. Keep EVM observations outside the native ledger, trading controls and account reconciliation.

## Access, cost and rights

| Capability | Classification | Published terms and operational implications |
|---|---|---|
| GraphQL and authentication | Verified | POST fixed queries to `https://graph.codex.io/graphql`. Send the secret directly in `Authorization`. Bearer applies to short-lived JWTs. [Authentication](https://docs.codex.io/concepts/authentication) |
| Streaming | Verified | GraphQL subscriptions use `wss://graph.codex.io/graphql` with Authorization in the connection initialization payload. Growth allows 300 connections per key. Codex also documents server webhooks. [Subscriptions](https://docs.codex.io/concepts/subscriptions) · [Limits](https://docs.codex.io/concepts/rate-limits) · [Webhooks](https://docs.codex.io/concepts/webhooks) |
| Published plans | Verified | Entry tier lists $1 activation, 10,000 CU per rolling 30 days, 5 requests/s and one key. Growth starts at $360/month for 3M CU, 300 requests/s and five keys. Tiers extend to 50M CU. The 3M tier shows $138 per extra million with auto-scale. Enterprise is custom. [Pricing](https://www.codex.io/pricing) · [Metering](https://docs.codex.io/concepts/compute-units) |
| Query and stream cost | Verified | Base CU per call are 4 each for `getNetworks`, `getNetworkStatus`, `balances` and `token`, and 10 for `getTokenEventsForMaker`. A balance page plus one swap page starts at 14 CU before object charges. Transfers cost 1 CU/message plus 1 CU/MB and 0.25 CU/minute per open subscription. Measure with `usageData`, cap spend and keep auto-scale off. [Cost table](https://docs.codex.io/concepts/compute-unit-costs) · [Billing](https://docs.codex.io/concepts/compute-units) |
| Licensing restriction | Verified | The public terms require advance written permission for specified commercial reuse and distribution of service content. [Terms of Service, Content](https://dashboard.codex.io/terms) |
| Kataret production rights | Unverified | Obtain written API-data terms covering public display, caching duration, attribution, derived metrics, exports and redistribution before launch. Credits alone establish no such rights. |
| Participant allocation | Reported | The organizer's 16 December guide lists 9M CU per team from Codex / Defined. Register each builder individually, form a team of 1–5 and designate the lead. Resources go to the lead's registration email. Claim once per team. Lead changes retain prior claims. Late teams use existing allocations. [Archived organizer guide](track-c-audit-evidence/protocol/hackathon-guide.md) · [Overview](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/overview) |
| Winner allocation | Reported | Each of the top three main-track teams is offered 50M CU, valued by the organizer at $18,000. This is a separate prize. [Prizes](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/prizes) |
| Kataret eligibility and balance | Unverified | Confirm registration, eligibility, claim status, expiry, plan features, billing and overage settings with the lead and sponsor. The current resource instructions were inaccessible during review. Budget zero committed credits. [Resources](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/resources) · [Rules](https://taikai.network/en/kinetiq/hackathons/ElysiumPrecompilesHackathon/rules) |

## Existing coverage and incremental value

| Existing capability | Classification | Boundary with Codex |
|---|---|---|
| QuickNode | Verified | [Signed receiver](../../cmd/elysium-streams/main.go), [mainnet block validation](../../cmd/elysium-streams/batch.go) and [512-block index](../../cmd/elysium-streams/index.go) index transaction hashes and reorg handling. Codex could add decoded swaps, token context and older indexed activity. Keep block evidence independent. |
| Alchemy | Verified | [Optional probe fallback](../../internal/elysium/fallback.go) provides Elysium EVM RPC connectivity on both networks. Keep chain and block checks there. Codex adds indexed address queries. [Track J](../integration/track-j-native-elysium-integration.md) |
| CoinGecko | Verified | [Track N](../integration/track-n-coingecko.md) supplies cross-market USD quotes, market cap, volume and seven-day history. Prefer it for Market Pulse. Codex adds contract-level liquidity, holders and DEX trades. |

## Minimal Go proposal

1. **Validate first.** Following separate authorization, check `getNetworks` and `getNetworkStatus` for 99901. Compare a public sample wallet, token decimals and a known swap against independent RPC or explorer evidence at matching blocks. Record lag, coverage gaps and actual CU. Require usage rights and a hard budget before enabling.
2. **Start with two reads.** An optional server-only `internal/codex` client behind `cmd/outcomes-api` could fetch current balances and one bounded page of maker swaps on explicit request. Use a fixed HTTPS origin, server-held key, no redirects, deadlines, response caps and typed variables. Validate the address and returned network. Reject GraphQL errors even on HTTP 200. Preserve integer units and exact decimal strings.
3. **Isolate results.** Scope cache and in-flight requests by network, address, operation and cursor. Carry provider, source block/time where available, retrieval time and completeness. Clear previous results on wallet or network change. Fail closed on missing credentials, quota exhaustion, stale or mismatched data. Keep fixture mode offline.
4. **Defer streams and rankings.** Revisit only after verifying demand, Elysium support, gap handling and measured cost. Exclude trade execution, native activity inference and portfolio P&L from this scope.
