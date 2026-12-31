# Elysium HIP-4 compatibility — Track J

> Historical report. See the [December 28 activation matrix](../research/track-j-2026-12-28.md) for current HIP-4 evidence and remaining gates.

Reviewed 19 December 2026. Sources and live evidence: [precompile verification](elysium-precompile-verification.md), `experiments/track-j/manifest.json`, `*-system.json`, and archived official HIP-4 documents. Each row below applies **independently to mainnet and testnet**; no identifier, authorization, collateral or nonce is shared across those networks.

| Operation | Elysium status | Current provider / implementation | Missing native evidence |
|---|---|---|---|
| Market discovery | Unverified | Hyperliquid SDK; public reads | HIP-4 enumeration ABI/address and matching current markets |
| Outcome metadata | Unverified | Hyperliquid SDK | Identity, original spec and units |
| Grouped question metadata | Unverified | Hyperliquid SDK | Question linkage and complete response |
| Best bid / ask | Unverified; general books Reported | Hyperliquid native book extrema | Outcome identity, price/quantity scaling and timestamp |
| Full depth | Unverified; general books Reported | Hyperliquid book and shared stream | Completeness, gas/limits and depth encoding |
| Native outcome prices | Unverified; general prices Reported | Hyperliquid exact decimals | Quote denomination and bounds |
| Outcome balances | Unverified; general balances Reported | Hyperliquid native spot balances | Outcome token namespace and ownership linkage |
| Quote balances | Unverified; general balances Reported | Hyperliquid spot balances | Account linkage and quote-token identity |
| Open orders | Unverified | Existing Hyperliquid execution readers; public execution gate closed | Native read schema, identity and completeness |
| Historical data | Unverified | Existing Hyperliquid candles / recorded quote history | Official history API and provenance |
| Settlement status | Unverified | Hyperliquid HTTP reporting | Native status interface and trust model |
| Settlement fractions | Unverified | Hyperliquid exact HTTP fraction reporting | Native fraction units and authentication |
| Native order placement | Unverified; generic keeper Reported | Public writes disabled | Published writer ABI, HIP-4 intent and authorization semantics |
| Native cancellation | Unverified; generic agent cancellation Reported | Public writes disabled | Cancel encoding and original intent reconciliation |
| Authenticated settlement | Unverified | No proof adapter enabled | Published authenticated interface and verification model |
| Non-custodial revenue sharing | Unverified | No fee adapter enabled | HIP-4 eligibility, entitlement and reconciliation |
| Meaningful market-guard contract | Blocked | Proposed only | Verified reader, units, freshness, depth and failure behavior |

Elysium provider selection remains closed for every HIP-4 row. Existing enabled read capabilities route to Hyperliquid before the request, and expose an explicit fallback reason in provenance. Historical fixture mode remains labeled separately. Unknown networks and unsupported read operations have no eligible adapter. Known unavailable or stale observations are rejected by the observation-selection helper; it does not turn upstream retrieval time into a proven HyperCore freshness timestamp. Existing caches retain original provenance and observation timestamps. No extra Elysium request is made for every market read.

## Asset and comparison gates

Preserve SDK encoding `10 × outcomeID + side`, coin `#encoding`, token `+encoding`, asset `100000000 + encoding`. The [official asset-ID document](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/asset-ids) is archived. Elysium acceptance of that namespace is unverified; ordinary spot/perp interfaces do not establish outcome support.

Local upstream discovery returned 366 mainnet and 725 testnet market definitions in separate HTTP observations (`local-upstream-*.json`). These are Hyperliquid observations only. Without an official Elysium HIP-4 interface, matched price/balance comparisons, invalid-asset/unsupported-asset live probes, precision and completeness tests cannot be meaningfully conducted. No fixture is described as live Elysium evidence.

## Proposed smallest contract

After verification, a read-only market guard should consume the official reader, assert exact network/market/asset identity, source block/time and freshness, price bounds, maximum spread and minimum displayed liquidity in official integer units. Reject unsupported, malformed, stale, incomplete and unavailable results. Do not sum dual books as independent liquidity. Guard success does not imply order acceptance or reserve liquidity. No synthetic token, payout oracle or contract was introduced. Deployment remains separately unauthorized.

## Execution boundaries

The existing immutable `execution.Binding`, journal and unknown-state reconciliation remain in use. Native authorization already binds Hyperliquid explicitly; no new Elysium signing or writer path is enabled. Do not invent Elysium states until the official asynchronous lifecycle can be mapped onto existing transitions. Inclusion, keeper acceptance and native acknowledgement must be separate evidence. No provider changes after authorization, ambiguous cross-provider retries or callback acceptance were added. Duplicate callback tests are inapplicable until an authenticated callback interface exists.
