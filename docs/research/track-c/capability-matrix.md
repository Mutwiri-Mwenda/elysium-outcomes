# Provider selection and feasibility

See [current re-verification](reverification-2026-12-16.md). The builder-fee row below is qualified per network: testnet documented but untested, mainnet Unverified because the HIP-4-specific exception source is Testnet-only. Neither is enabled. Current RPC/SDK evidence supplements the historical samples below.

Observation date 16 December 2026 UTC. Elysium network documentation identifies testnet 99801 and mainnet 99901. Hyperliquid mainnet and testnet are separate source namespaces. Every row is evaluated independently. Existing SDK read execution and exact fixture tests remain valid evidence. Current observations and deployment limitations are recorded in evidence.md.

## Operation matrix

E denotes Elysium. H denotes native Hyperliquid. E candidate interfaces have no verified HIP-4 ABI/address pair in the retrieved documentation. This is an unverified capability, rather than proof of protocol-wide lack of support. Existing H read operations use the canonical SDK admission pipeline. All write selection is provisional until authorization, precision and transaction evidence satisfy the execution gate.

| Operation | E status, both networks | H status | Selected path and dependency | Trust and fallback condition |
|---|---|---|---|---|
| Market discovery | Unverified | Experimentally verified historical SDK | H OutcomeMeta | HTTP source plus configured network; migrate only with verified metadata schema |
| Market definitions | Unverified | Experimentally verified historical SDK | H metadata | Preserve exact original values and unknown fields |
| Grouped questions | Unverified | Experimentally verified historical SDK | H metadata question references | Missing historical references retain unknown definitions |
| Order books | EL1Read officially documented, HIP-4 untested | Experimentally verified historical SDK | H OutcomeOrderBook | Snapshot is a time-specific observation; E onchain read requires ABI and comparison |
| Best prices | EL1Read documented, HIP-4 untested | SDK extrema verified with fixtures | H best bid/ask | Midpoint is indicative; limit order price remains user-authorized |
| Liquidity analytics | EL1Read documented, HIP-4 untested | Exact local analytics tested | H single-side depth/spread | Complementary books can expose shared liquidity |
| Spot balances | EL1Read documented, HIP-4 untested | Historical account captures verified | H SpotBalances | Account identity and token presence preserved |
| Outcome balances | Asset namespace unverified | Historical +token entries verified | H native account balances | No Elysium-native token is inferred |
| Order submission | Keeper lane documented, activation and HIP-4 unverified | Asset-ID namespace documented, generic exchange documented, HIP-4 submission untested here | Disabled; E preferred if proven, H candidate fallback | Requires verified precision, signing, funded owner and explicit transaction authorization |
| Order cancellation | Same writer dependency | Generic oid/cloid cancel documented, HIP-4 untested here | Disabled | Must use original provider, account and network |
| Order status | Callback behavior documented, ABI unavailable | orderStatus documented | Planned H reconciliation after safe read weight audit | No transaction inclusion or callback alone proves a fill |
| Execution reconciliation | Asynchronous callbacks documented | orderStatus, openOrders and user fills documented | Planned native authoritative observations | Response-dependent fills stay unavailable until conservative admission established |
| Position ownership | Keeper described as trading on user account | Native +outcome balances observed | H ownership, E interface pending | Master account retains access; agents may cause trading losses |
| Settlement observation | No verified HIP-4 report method | SDK mainnet/testnet reports and null tested | H OutcomeSettlement | Unauthenticated HTTP observation |
| Financial settlement | Elysium payout contract unnecessary for native Core balances | Automatic conversion documented | Native HyperCore, untested transaction lifecycle | Quote token and supported fractions matter; no independent Elysium payout |
| Asset bridging | EVM/ERC-20 bridge documentation available, HIP-4 mappings unverified | Existing native Core holdings need no new bridge | Not required for selected ownership path | HYPE gas funding is distinct from trading collateral |
| Builder fees | Native incentives described, automatic app entitlement unverified | HIP-4 buy/sell quote fees documented | H builder candidate disabled pending approval tests | Main-wallet approval, cap, recipient and fill attribution required |
| Ecosystem incentives | Officially documented allocation, terms unverified | No equivalent presumed | No guaranteed revenue selected | Requires published eligibility and payout terms |
| Independent state proofs | Sequencer attestation explicitly documented | No state-proof interface verified for the required reports | Disabled | Elysium receipt establishes L2 inclusion, not a HyperCore state proof |

The same provider brand across two networks does not imply shared identifiers, collateral, agent approval or nonce ownership. Registry entries retain network qualification. Downtime can select another provider only before a new authorization. A pending operation never migrates automatically.

## Gates and acceptance conditions

| Gate | Current result | Evidence and selected provider | Next evidence required |
|---|---|---|---|
| A Native liquidity/execution | Read liquidity verified; writes pending | H SDK snapshots, E writer documentation | Authorized testnet order plus authoritative native status, cancel and fill evidence for E or H |
| B Ownership | Native balance observations verified; write-owner linkage pending | H account captures; E account-agent design docs | Before/after same-account balances and independent exit/revocation test |
| C Settlement | Native automatic lifecycle documented; reports observed | H native quote conversion and SDK reports | Approved testnet outcome with recorded pre/post balances, denomination and rounding |
| D Revenue | HIP-4 mechanism documented; attribution untested | H optional builder argument and main-wallet approval | Approved testnet fee cap, partial-fill attribution, recipient and claim evidence |
| E Elysium availability | Chain identity verifiable; HIP-4 read/write interface remains unverified | E public RPC and current docs | Published per-network precompile/writer address, ABI, units, gas, version and activation evidence |
| F End-to-end | Pending transaction authorization and capability tests | No submission enabled | Full authorization→submission→status→ownership→settlement record under one provider binding |

## Recommendation and roadmap

Choose architecture B as a proposal. Keep the current frontend and direct SDK observations. Use a verified Elysium read where onchain constraints benefit from it. Prefer Elysium writes when the writer is activated and its HIP-4 behavior is verified. Investigate direct H writes in parallel, with an explicit provider disclosure and no Elysium-native execution claim for that path.

The next implementation checkpoint needs approval of this architecture, the precise least-privilege wallet model and reconciliation persistence. The transaction checkpoint additionally needs a named testnet account, spending and fee caps, approved markets, deployment permissions if needed, and revocation/exit procedures. Independent read-side operational safeguards can be implemented after architecture review without registering agents or submitting orders.

## Track J update

See the [19 December operation matrix](../elysium-hip4-compatibility.md) and [pinned RPC/ArbSys observations](../elysium-precompile-verification.md). Generic connectivity and stock Nitro ArbOS 61 are verified; no HIP-4 native approval was added to this research registry. The historical matrix above retains its original observation scope.
