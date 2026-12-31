# Track I — liquidity intelligence

`/liquidity` adds a dedicated dashboard connected to the same observations, market links, research desk and E/F exact execution arithmetic. It retains Kataret's colours and typography.

## Rankings and visible analytics

The dashboard shows observed/fresh/two-sided/complete-score counts, spread and USDC bid-notional distributions, tightest/widest spreads, low depth, concentration, high slippage, improving/deteriorating spreads when comparable history exists, ranking/filter controls and cross-market execution comparisons. Missing observations are never zero-valued ranks. Empty, one-sided, crossed, stale and historical books are visibly distinct; incomplete books receive no complete quality score.

Every row shows selected metadata outcome, bid/ask, spread bps, bid/ask shares and notional, imbalance, concentration, selected-size slippage, score and freshness. Side zero is sampled once; complementary books are not added together. Distribution counts cover only eligible fresh observations. USDC-notional rankings avoid equating unrelated currencies; comparisons reject different or unknown quote currencies.

## Exact formulas

Reuse E/F BigInt rational calculations for all client financial estimates; scanner calculations use exact Go rationals. Rendering-only coordinates may use floating point.

- Bid/ask notional = sum(price × displayed quantity) on that side.
- Midpoint = (best bid + best ask) / 2, only valid two-sided uncrossed books.
- Relative spread bps = 10,000 × (best ask − best bid) / midpoint.
- Imbalance % = 100 × (bid shares − ask shares) / total displayed shares.
- Concentration % = 100 × largest level quantity / total displayed shares.
- Reference shares = quote amount / best ask, rounded toward zero to 18 places in E/F client calculations.
- Consume sorted asks up to the reference shares; never extrapolate beyond levels. Filled/unfilled shares, sum(price × taken shares), VWAP and slippage use exact rational intermediates. VWAP is displayed to 18 places, slippage to four bps places under inherited half-even rounding. Unknown fees are excluded.

Selectable reference amounts: 25, 100, 250, 500, 1,000, 2,500 quote units. Up to four selected markets show filled/unfilled shares, VWAP, slippage, displayed depth and age. These are unconstrained displayed-depth references, not executable market orders or guarantees. No order size is sent into a financial execution action.

## Complete quality score

A score is available only for a verified USDC quote and fresh two-sided valid book with a **complete displayed 100-quote-unit buy reference**, known spread/concentration/slippage and all required inputs:

`40 × (1 − min(spread_bps/1000,1)) + 40 × (1 − min(buy_slippage_bps/1000,1)) + 20 × (1 − concentration_percent/100)`.

Each score exposes this formula in its row. Weights total 100; zero is a legitimate measured score, missing is unavailable. This measures sampled execution conditions, not expected investment return. Scores depend on the stated reference size, not arbitrary inferred trade intent. Cross-currency comparisons require equivalent verified quote identity; no FX conversion is invented.

## History and opportunities

Actual scanner samples support spread, displayed bid-share depth, imbalance and then-displayed 100-unit slippage history. Missing intervals remain gaps. No past book is reconstructed from current levels, and no executed volume/trades are inferred. Opportunity cards are analytical conditions only, with source timestamps and inspection links; no guaranteed market-maker profit or automated market making is introduced.

## Verification and operation

**Verified controlled workflows:** ranking/table output, exact same-currency cross-market comparisons, six responsive widths, mobile navigation, source/receipt staleness, empty/one-sided/crossed financial behavior and disabled trading. [Results](../../experiments/track-ghi/browser/results.json), [desktop](../../experiments/track-ghi/browser/liquidity-1440.png), [mobile](../../experiments/track-ghi/browser/liquidity-390.png).

The inherited Go/race, financial vectors, frontend/browser/accessibility suites are retained. The inherited stream cleanup test exposed observable subscriber closure preceding release of its finished writer slot; cleanup now releases that slot first, and the original assertions passed 100 race-enabled repetitions without relaxing tests.

Run `API_PORT=8093 WEB_PORT=3104 ./scripts/start-local.sh upstream` from `/private/tmp/kataret-track-ghi`; frontend http://127.0.0.1:3104, backend http://127.0.0.1:8093. Use `fixture` for historical captures. Existing services are preserved. See [Track G](track-g-market-discovery.md) and [Track H](track-h-market-intelligence.md) for catalogue, coverage, storage, research and provider contracts.

**Reported:** source quote values and metadata; no authenticated settlement or execution proof is claimed. **Unverified/limited:** whole-market coverage, equivalent Elysium analytics, paid AI, complete trade tape, complete long-term liquidity history and production multi-replica coordination. Reliable POSIX persistence, coordinated egress, monitoring/backups, authenticated AI access and validated public proxy behavior are production requirements. Public financial execution stays disabled. No wallet signatures, orders, funding, agents, merges or deployment occurred.

Final commits, actual public-read verification and hosted CI results are recorded in the PR and delivery evidence. Controlled screenshots are clearly identified and never presented as public-market activity.

## Executed local results

Verified: full `go test ./...`, `go test -race ./...`, build, vet, module integrity and SDK documentation checks pass. The Next npm distribution contains unrelated Go proxy tests, so local broad Go checks temporarily move npm dependencies outside the checkout and restore them in `finally`; no module path or third-party tests change. Final focused API/race tests include exact threshold boundaries, real 16-row capacity, persistence/restart, negative/late evaluations, related-outcome role/side/currency/freshness validation, strict research requests and provider mocks.

All inherited frontend suites pass: integration, capabilities, native preparation, wallet consent/invalidation, orders, approved-testnet mocks, stream, terminal, interactions, 24 responsive views and six primary-page accessibility checks. New discovery unit/fixture tests pass. Eight official-reference vectors were regenerated offline and matched; registry validation covers 38 entries and five Python tests. No real signature, provider payment or financial write was performed. [Logs](../../experiments/track-ghi/verification).

Implementation checkpoints: backend `b9bdbc5`, product UI `6d7c908`, browser/CI and integration refinements `7ee697d`. Final evidence/CI head is recorded with the draft PR, targeting E/F rather than main. No PR #6/#7 merge and no production changes.

**Verified public browser check:** the actual live liquidity table rendered observed public books, linked into the shared live terminal and retained disabled trading. Source/network switching and deterministic research passed with zero page errors or financial API writes. [Actual results](../../experiments/track-ghi/live/results.json), [live liquidity screenshot](../../experiments/track-ghi/live/liquidity-desktop.png). Cold/quiet source books correctly become stale instead of retaining invented fresh rankings.
