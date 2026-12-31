# Settlement and attribution · 31 December 2026

**Verified in [HIP-4 mechanics](https://hyperliquid.gitbook.io/hyperliquid-docs/hyperliquid-improvement-proposals-hips/hip-4-outcome-markets).**
Settlement automatically converts primary and complementary shares to quote
at s and 1 − s respectively. No manual redemption step is documented for
these shares. A pre-settlement split or merge changes inventory. The two
books share liquidity, so never add their depth. The
[deployer rules](https://hyperliquid.gitbook.io/hyperliquid-docs/for-developers/api/hip-4-deployer-actions)
permit standalone fractions in [0,1]. Question members settle to 0 or 1.
Sequential zero settlements can precede the winner. Do not infer a winner,
fallback payout or cancellation from an empty book, deadline or missing report.

**Read evidence.** [EL1Read](https://elysium.kinetiq.xyz/docs/el1read-available-data.md)
0x814 reports 0 never existed, 1 active, 2 settled with value scaled by 10⁸,
3 settled without available value. The API declines 0 as a settlement source,
returns null with active provenance for 1, validates exact bounds and question
semantics for 2 and omits amounts for 3. An unavailable question identifier
does not prove standalone status. Direct settledOutcome is an HTTP report.
See [runtime evidence](track-q-native.md). Account credit, actual rounding
and exceptional resolution for a specific holding remain unverified.
Reconcile original-network owner inventory and quote ledger around settlement
before asserting proceeds. No claim contract or second payout path.

**Builder fees remain disabled.** [Builder codes](https://hyperliquid.gitbook.io/hyperliquid-docs/trading/builder-codes)
describe a main-wallet maximum approval, per-order builder address and rate
in tenths of a basis point, collection in quote or collateral and referral
claims. Spot buys are excluded. The builder needs standard account mode
and at least 100 USDC perps account value. This general mechanism does not
verify HIP-4 eligibility, fee caps by side or EL1Write support. Keep
BuilderProposal preview-only. Never substitute a deployer fee or custody funds.

Before any proposal require official outcome support, owner opt-in, revocation
checks, exact fee disclosure and venue-specific limits. Reconcile builder fill
exports by network, builder, account, order and trade against original fills,
fee asset and referral totals. Quarantine missing or conflicting entries.
Keep accrued, claimable and actually received amounts separate. No assumed
revenue from volume or approvals.

**Release blockers.** Establish operator and user jurisdictions with counsel
before access or monetization. Review event-contract authorization, gambling,
intermediary and referral rules, sanctions, customer eligibility, advertising,
privacy, tax and market-data rights. The [CFTC overview](https://www.cftc.gov/LearnandProtect/PredictionMarkets)
is a US starting point. No jurisdictional permission is established.
