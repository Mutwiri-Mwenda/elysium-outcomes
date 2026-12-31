# Settlement and revenue — Track J

> Historical report. See the [December 28 activation matrix](../research/track-j-2026-12-28.md) for current HIP-4 evidence and remaining gates.

Reviewed 19 December 2026. No financial action or fee activation occurred.

## Settlement

[HIP-4](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets) documents automatic native conversion of the two outcome sides using complementary fractions. Kataret preserves native HyperCore assets, liquidity and settlement, and only displays reports. Current HTTP reports are not independent state proofs.

| Evidence class | Current verification | Trust / limitation |
|---|---|---|
| Hyperliquid HTTP settlement | Existing SDK fixtures and exact fractions; no new settlement transaction | Endpoint report, not cryptographic authentication |
| Elysium sequencer-attested read | General design Reported | Sequencer's archived HyperCore inputs; no verified HIP-4 settlement call |
| Keeper callback | General design Reported | Asynchronous keeper observation; callback authentication and nonce ABI unavailable |
| Cryptographically authenticated settlement | Unverified | No usable official proof/commitment verification interface established |

Original specification, resolution status/fraction, timestamp/block and before/after outcome/quote balances must be tracked independently when the official interface exists. This assignment did not observe a full settlement lifecycle and does not establish resolution timestamps, settlement blocks or balance-change authentication through Elysium. A response-byte commitment is not an independently authenticated HyperCore state root. No trustless settlement claim or alternative payout oracle is justified.

## Revenue

| Mechanism | Network / status | Authorization and blockers | Enabled |
|---|---|---|---|
| HyperCore builder fee | Generic rules Reported; HIP-4 exception Reported on testnet only | Main-wallet fee-cap approval, eligible recipient, order attribution and fill reconciliation | No |
| Outcome deployer fees | Testnet-only deployer actions Reported | Requires deployment role/venue and configured fee scale; mirroring someone else's market creates no entitlement | No |
| Elysium sequencer incentive allocation | Official overview Reported; app entitlement Unverified on both networks | Kinetiq eligibility, terms, recipient and payout evidence needed | No |
| Application fee | No mechanism configured on either network | Separate user authorization and transparent accounting required | No |

[Builder codes](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes) describe per-order protocol fee attribution, a main-wallet maximum-fee approval and recipient eligibility (100 USDC perps value, standard account mode). Generic spot buy limitations cannot decide HIP-4 compatibility. The archived [HIP-4 deployer actions](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions) page explicitly says Testnet-only and describes buy/sell outcome builder fees in quote tokens on a best-effort basis. It also describes a deployer fee scale. Neither statement verifies mainnet HIP-4 entitlement or actual Kataret revenue.

Builder fee accounting would require recipient/cap validation before authorization, exact quote-token units, per-fill attribution (including partial fills), duplicate suppression and reconciliation of charged versus expected fees. Absence of a fee in an ambiguous response must not trigger a second financial submission. None of these fees is activated here.

Native protocol attribution can conceptually produce app revenue without custody of user principal, but actual HIP-4 applicability and Kataret's entitlement remain unverified. HyperCore trading fees and Elysium sequencer revenue are distinct sources. An advertised allocation is not an automatic grant to this application.
