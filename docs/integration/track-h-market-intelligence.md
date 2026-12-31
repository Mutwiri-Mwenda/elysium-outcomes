# Track H — market intelligence, signal ledger and research

## Visible experience

Signals is a primary Markets tab with scanner coverage, active/resolved counts, last scan, a research desk, market audit panel and large variable-width signal cards. Cards expose original reference/trigger evidence, current data, risks, windows, source timestamps, spread/depth, hypothetical evaluations and inspect/analyse/draft/share actions. Filters cover category, type, state and chronology. `/signals/{id}?network=...` preserves immutable original evidence; unavailable/retired IDs are explicit. Sharing only copies a public link, never sends messages or exposes wallets.

## Bounded observation policy

The scanner reuses the existing shared MarketStream and existing shared HTTP admission (880 sustained + 120 burst, unchanged from E/F). It opens no per-market WebSocket. Each network selects at most eight side-zero candidates from the startup catalogue, preferring non-reported-settled entries and verified upcoming reference events, with stable ID ordering. Four subscriptions per network rotate every 120s; sampling is at most every 5s. This reserves at most eight background subscriptions from the existing 200-book SDK capacity. Interactive SSE retains its original 16-client admission.

Selection is fixed for the process lifetime; restart refreshes the candidate universe. Actual selected IDs, unobserved/stale IDs, coverage, last scan and limits are inspectable in the UI. This is a small observed subset, not a scan of every market. Metadata is a startup snapshot for scanner selection; the normal catalogue retains its existing cache/read behavior.

At most 16 rows total retain 64 actual full L2 observations (20 levels per side) each. Source and receipt age must both be <=15s, future skew <=2s; connection generation must match. Replays/out-of-order timestamps never become new evidence. Both networks are isolated. Background recording reuses the E/F history store (32 series, 2,048 points/series, 1MiB/file, 32MiB total, 30-day age ceiling; actual point/byte caps shorten coverage). Sixteen background identities leave nominal room for sixteen interactive history series; existing full stores can reject new series. Recording failures are disclosed and do not disable live books.

## Deterministic signal rules

Thresholds are operator configurable via strict `KATARET_SCANNER_THRESHOLDS` JSON using the six fields `MomentumPP`, `DepthPercent`, `SpreadBPS`, `ImbalancePercent`, `ConcentrationPercent`, `SlippageBPS`, `RelatedDeviationPP`. Values must be positive bounded decimal strings. Defaults:

| Signal | Rule |
|---|---|
| Momentum | absolute midpoint movement >=2 percentage points |
| Liquidity increase/withdrawal | displayed side-zero bid+ask notional changes >=25% |
| Spread compression/expansion | exact relative spread changes >=100 bps |
| Imbalance | abs(bid quantity − ask quantity) / total quantity >=60% |
| Concentration | largest displayed level / total quantity >=50% |
| High slippage | displayed 100-quote-unit buy-reference slippage >=100 bps; partial status retained |
| Catalyst | validated upcoming reference event within 24h |
| Quote activity | at least 12 distinct sampled source timestamps within 60s; not trades |
| Related pricing discrepancy | documented policyRateDecision roles only; all three named USDC midpoints fresh/comparable, sum differs from one by >=5 pp; one canonical anchor signal retains all three original observations; not executable arbitrage |
| Quality change | observed empty/one-sided/two-sided/crossed book shape changes |

Triggers need comparable actual observations 10s–5m apart. Exact rational arithmetic precedes threshold comparisons; finite decimal money arithmetic remains exact. Recurring derived ratios serialize to at most 128 decimal places for evidence/display. No binary floating-point financial decisions. Missing midpoint/spread suppresses corresponding signals. One-sided/crossed books never acquire synthetic midpoints or complete quality scores.

Generation is bounded to three new signals per market per five minutes, deduplicated by network/market/type for 30m. IDs hash network, canonical market, side, type and original trigger source timestamp. No directional recommendation follows from momentum/imbalance. Only the documented policyRateDecision three named roles support the implemented analytical sum check. Other payout relationships, fallback costs and executable arbitrage remain unverified. Question membership alone never triggers a discrepancy. All three triggering observations remain in original related evidence.

## Durable ledger and evaluation

At most 96 signals, seven-day age retention or oldest-first capacity eviction irrespective of success. Private single-owner POSIX lock; bounded 8MiB JSON snapshots use private temporary write, fsync, rename and directory sync before publication. Corrupt identities fail closed. Storage errors retain previously published signals and are disclosed. API responses are capped at 2MiB. List views omit subsequent full snapshots; a signal detail request returns its original evidence and retained subsequent observations. Historical chart rows omit redundant full books while preserving actual metrics; current books remain available for exact comparisons.

Reference, trigger, original ID, market, timestamps, formula, explanation and risk are immutable. Up to eight subsequent observations are retained. Evaluation is the first valid fresh observation after 30m and within 24h; after 24h an unevaluated signal expires, with no invented late result. Missing current data is displayed as unavailable, separate from durable active/resolved state. Negative evaluations remain retained under the same policy.

Hypothetical return = 100 × (evaluation midpoint − original reference midpoint) / reference midpoint, only for positive known reference and known evaluation. Fees/slippage excluded; never actual P&L, win rate or forecast. Analytical evaluation is not market settlement.

## Research contracts and optional provider

`GET /api/research?network=&preset=&market=&question=` is deterministic and never billable. Presets: scan, liquidity, compare, movement, catalysts, costs, concentration, market. Strict canonical network/ID validation, question <=600 characters, query <=1,800 bytes, at most eight rows/20 events, two internal tool results, process-wide one request/5s with burst two. No arbitrary URLs or tool names, and no additional provider market reads. Tool results use existing cached observed books/history/metrics and actual metadata relationships. Costs are explicitly a **100 quote-unit reference**, not an inferred amount from natural language. Findings expose data, timestamps, source limitations and missing observations. Model arithmetic is never authoritative.

The generic configurable server adapter has this contract:

- Operator config: `KATARET_AI_URL` (trusted HTTPS adapter), `KATARET_AI_MODEL` (explicit model), `KATARET_AI_KEY` (server credential), and `KATARET_AI_BILLING_AUTHORIZED=1` only after separate owner authorization. No model/provider is hardcoded or purchased.
- Explicit same-origin `POST /api/research?...` requests optional interpretation. `KATARET_APP_ORIGIN` names the trusted frontend origin; local default uses `http://127.0.0.1:$WEB_PORT` (default 3000). GET never calls the provider. A frontend proxy does not require trusting arbitrary Host/Origin values.
- Adapter request JSON: `model`, `question`, bounded `tools`, `maxOutputCharacters:4000`, `instruction`. Response JSON: matching `model`, `analysis` string <=4,000 characters. This is a generic adapter contract, not a claim of direct compatibility with every AI vendor API.
- One concurrent provider call; max20 calls/process, 10s timeout, 256KiB input, 16KiB response, no redirects; cancellation propagates. Scanner mutex is not held during provider calls. Production requires authentication and provider-side spending controls before exposing billable augmentation.
- Source descriptions and user strings are untrusted data, never tool instructions. Model output is rendered as text and labelled interpretation; deterministic evidence remains separate. No signing, execution, funding, transfers, agent, arbitrary network or wallet tools exist.

**Verified:** deterministic mode works without credentials; mocked provider tests validate bounds, cancellation and server-side authentication. **Unverified:** live paid AI provider behavior. No authorized provider credentials were found and no billable AI calls were made. The optional AI control remains unavailable until configured/approved.

## Evidence and limitations

[Controlled browser results](../../experiments/track-ghi/browser/results.json), [research desk/large cards](../../experiments/track-ghi/browser/signals-1440.png), [mobile](../../experiments/track-ghi/browser/signals-390.png), [shared signal detail](../../experiments/track-ghi/browser/signal-detail-1440.png). These rich signal scenarios are explicitly controlled test data; real market signals depend on actual coverage and threshold crossings. Hosted CI and final head are linked in the PR/delivery. Elysium equivalent data is unverified, so the existing Hyperliquid fallback remains. Public execution, approval plans, wallets, journaling and signing vectors retain their safety boundaries.

**Verified public verification:** the live scanner generated three real signals at capture time from four observed mainnet markets; one book was fresh at that instant. Deterministic research and the existing shared terminal stream passed. [Actual public evidence](../../experiments/track-ghi/live/results.json), [research screenshot](../../experiments/track-ghi/live/research-desktop.png). These numbers are timestamped observations, not a guarantee of continuously fresh or whole-market coverage. No paid model calls occurred.

Final research invalidation review reproduced a late transport-completion race on the previous build. The request identity is now cleared on network/market/question/preset/provider-mode changes and cancellation, and aborted responses cannot publish results. A controlled transport intentionally ignores aborts: [before-fix failure](../../experiments/track-ghi/verification/research-race-before.txt), [after-fix pass](../../experiments/track-ghi/verification/research-race-after.txt), [G–I fixture rerun](../../experiments/track-ghi/verification/frontend-ghi-final.txt). No paid AI request occurs in this test. Review is [draft PR #8](https://github.com/Mutwiri-Mwenda/elysium-outcomes/pull/8), targeting E/F with no merge/deployment.

An older PR frontend run completed every inherited stream assertion, then failed while closing a still-running mocked `route.fetch` callback. The test now drains its route callbacks with `unrouteAll({behavior:"wait"})` before disposing its context. No error suppression, assertion removal or financial-safety relaxation was introduced; hosted CI exercises the complete suite on the final head.
