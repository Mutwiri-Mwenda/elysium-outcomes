# Track F — professional read-only trading terminal

Kataret's market detail workspace now combines historical prices, live quotes, a clickable ladder, cumulative depth, execution-quality analysis, quote activity, rules/settlement and a persistent limit-draft sidebar. The screenshot references informed density and workflow; their branding, agents, vaults, parlays, tokens and unrelated discovery products were not copied. Landing-page design remains unchanged.

## Run

The completed Track D and other listeners are preserved. Track E/F uses independent local ports:

```sh
cd /private/tmp/kataret-track-ef
API_PORT=8092 WEB_PORT=3103 ./scripts/start-local.sh upstream
```

Open http://127.0.0.1:3103; API http://127.0.0.1:8092. `fixture` selects historical acceptance data instead. Stop this script's instance before switching modes. Default ports remain 8080/3000 when no environment override is supplied. Port checks refuse conflicts and never terminate unrelated processes. Locked dependencies install without lifecycle scripts. The startup command never supplies a testnet approval file or enables public trading.

## Layout and interaction

The palette, Instrument typography and Kataret identity are retained. The market screen uses compact sans-serif headings, tabular financial values, subtle borders and a central chart. Desktop has a sticky, internally scrollable limit-draft sidebar; mobile stacks it with an accessible jump-to-order link. Responsive SVG geometry keeps axes legible rather than scaling desktop text into unreadable mobile labels.

The ladder sorts copied bids descending and asks ascending, retaining exact price/quantity/order text. Cumulative quantities and depth bars represent only the selected book. Clicking a price modifies only the limit input. Request identity includes network/outcome/side/account/revision, and every context transition clears the previous clicked price and preview; an away-and-back transition cannot restore an obsolete suggestion. Ordinary quote updates never silently follow the market with a user's draft price.

Depth plots bid and ask cumulative shares, selected price levels, midpoint only when valid, keyboard/pointer/touch inspection and exact level readouts. Empty and one-sided books remain honest. Complementary books are not added together. Displayed depth is not total market liquidity or guaranteed execution capacity.

The chart's native candle and recorded quote architecture, source proof, retention and API are documented in [Track E](track-e-historical-market-data.md).

## Financial formulas and units

`terminal-math.ts` uses bounded, normalized BigInt rationals, not floating-point financial calculations. Rendering alone converts to Number for axes/coordinates/bar widths. Source financial strings remain authoritative.

- Cumulative quantity: sum of actual level quantities. Notional: sum(price × quantity), exact.
- Imbalance: 100 × (bid shares − ask shares) / (bid shares + ask shares); empty denominator is unavailable. It is not a predictive signal.
- Concentration: largest displayed level quantity / total displayed quantity × 100. It is not open interest.
- Relative spread display: SDK relative spread × 10,000 basis points. Crossed spreads retain their sign; invalid midpoint/probability and execution estimates are suppressed.
- Buy estimate consumes eligible asks ascending where price ≤ limit. Sell consumes bids descending where price ≥ limit. Each take is min(remaining requested shares, actual level quantity).
- Filled shares are the actual sum taken; unfilled = requested − filled. No levels or liquidity are extrapolated.
- VWAP = exact displayed notional / filled quantity, rounded half-even to 18 decimal places for display. No fill means unavailable VWAP/slippage.
- Slippage basis points = 10,000 × (VWAP − best ask) / best ask for buys; 10,000 × (best bid − VWAP) / best bid for sells, rounded half-even to four places. Spread and slippage are distinct.
- Quote-amount entry derives shares at the selected limit price, rounded toward zero at 18 decimals. This is a calculation bound, not a claimed native lot size. The underlying draft serializer retains its established input/asset bounds.

Illustrative 25/100/250/500/1000/2500 quote-unit sizes produce a slippage plot and exact reference table. Partial results are marked and never extrapolated beyond displayed liquidity. These unconstrained book references are not executable market orders.

## Draft behavior and safeguards

Only verified native limit-order forms (ALO, IOC, GTC) are exposed. Post-only drafts assume zero immediate fills. If their price crosses the observed book, the panel explains possible rejection rather than predicting a fill. IOC/GTC previews show eligible displayed fills and unfilled quantity at the chosen limit; future resting fills are not predicted.

Quote/share input, quick presets, click-to-price, direction, exact notional and native export are functional. After an explicit wallet connection, existing public balance reads can display total minus reported holds for the exact quote/outcome token; this is an observation, not guaranteed spendability. Known insufficient reported balance blocks preview. Unknown balances never become fabricated zeroes. A safe maximum control is not offered when fees/precision cannot be established.

Fees are explicitly unknown and excluded. Limit price × requested shares is known principal commitment, not a claim that unknown fees or every market's payout are zero. Tick/lot/minimum constraints remain unverified unless the independently authorized execution workflow establishes them; the export remains non-executable.

Payout arithmetic is shown only from a matching selected-market HTTP settlement report: shares × reported side fraction (SDK complement for side 1). Buy payout less limit cost excludes fees; for sells the settlement value belongs to shares relinquished, not a promised later payout. There is no universal assumption that every market pays exactly zero or one. Absent verified payout semantics/report, the panel says resolution-dependent.

Explicit wallet connection, owner validation, account/chain changes and draft invalidation reuse the existing wallet implementation. No new signer/domain, automatic signature, agent registration, builder fee, funding or order submission was added. Exports retain `executable:false` and no nonce/signature. The public trading button remains disabled. The approved testnet plan, execution journal, durable reconciliation and failure machinery are unchanged.

## Rules and truthful availability

Metadata-defined outcome labels are preserved, with existing verified template display aliases. Related question outcomes are independent comparisons, not assumed complementary positions. The rules panel formats source definition fields and keeps original text/native asset identity available in details.

A missing general deadline is neutral “Not reported”; opaque template time text is retained without inventing UTC/countdown semantics. Expiry is not confirmed settlement. Only a matching current-market report affects its settlement label or payout. HTTP settlement is explicitly reported/unauthenticated, not a cryptographic proof. Missing current definitions permit limited historical inspection without inventing outcome names or an executable draft.

Volume/open interest/full-day change remain unavailable unless supported by an appropriate complete source. Actual native candle base volume is labelled by returned window in the chart, never inferred from resting quantities. The activity feed is explicitly **quote activity, not executed trades**. Existing live `recentTrades` restrictions remain.

## Verification

Financial unit tests cover exact large integers/fractions, sorted cumulative depth, buy/sell VWAP and slippage, limits, partial fills, empty/one-sided/crossed books and invalid inputs. Historical tests cover identity, chronological/deduplicated merge, stale REST precedence, current-interval updates and separate native/quote semantics. Go tests cover durable sampling, replay/conflict handling, restart, corruption/capacity/retention, concurrency, strict queries and native read/cache/admission.

Inherited browser suites are retained. The interaction selector now expects the existing verified customer-facing “No” alias; its actual side/network/settlement assertions remain. No test's financial safety guarantee was relaxed. A removed disabled trading button was caught by the inherited suite and restored. Current test results and screenshot links are recorded in the final evidence bundle and delivery message.

A controlled acceptance harness runs real Go history/SSE through the built Next proxy, with test-only recorded quotes clearly labelled `controlled_test`. It exercises chart windows/crosshair/live updates, click-to-limit, buy/sell, quote/share input, partial fills, safe export, empty/one-sided/crossed data, network/side resets, mobile interactions and accessibility at 1440/1280/1024/768/390/360 pixels. These images are controlled test data, not actual market movement. Actual public integration is checked separately.

Local Go checks temporarily move npm dependencies out of the checkout and restore them afterward: this Next distribution contains unrelated Go proxy tests that `go test ./...` otherwise discovers. No module path is changed or third-party tests deleted. Hosted Go verification runs before npm installation; browser Go harnesses target `./cmd/outcomes-api` explicitly.

## Delivery and remaining limits

Feature checkpoints: `55a40b0` charts and `b9a7b4a` terminal/analytics, following the research/history/native checkpoints in Track E. The branch is stacked on Track D; neither main, PR #6 nor production is merged or deployed. Final commit, draft PR and CI status are provided with delivery.

Native availability and completeness remain market/window/network dependent. Recorded coverage is bounded and begins with real collection, with no synthetic backfill. Fees, market-specific executable precision/minimums, authoritative deadlines, open interest and complete trade tape are not fabricated. Public financial execution remains disabled. Public CDN/deployment behavior and assistive-technology usability beyond automated checks remain unverified. Production requires coordinated egress, reliable single-owner POSIX persistence, backups/monitoring and validated same-origin streaming configuration.

## Executed evidence — 18 December 2026

**Verified locally:** full Go tests and race suite, build/vet/module integrity, SDK documentation (75 files), eight independently regenerated signing vectors, registry (38 entries plus five Python tests), vulnerability scan (none found), TypeScript checking and production build. All inherited frontend integration/capability/native/wallet/order/testnet/stream/interaction suites passed. Responsive regression checked 24 views without errors; automated accessibility checked six primary pages with zero violations. Wallet/execution browser tests use mocks; no actual signatures or exchange writes occurred.

**Verified:** the real Go→Next→EventSource controlled terminal harness passed, including exact partial-fill previews, six widths (1440/1280/1024/768/390/360), mobile touch, zero page overflow, zero WCAG A/AA violations, zero browser errors and zero financial API writes. The inherited reconnection/stale/tab-isolation/proxy test passed over 36 seconds. See [controlled results](../../experiments/track-ef/browser/terminal-results.json), [desktop](../../experiments/track-ef/browser/terminal-1440.png), [mobile](../../experiments/track-ef/browser/terminal-390.png) and [verification logs](../../experiments/track-ef/verification).

**Verified public reads:** actual mainnet outcome 53892 (`#538920`) returned and rendered 166 one-hour candles in a seven-day window. Desktop/mobile and native-versus-quote switching passed: [response](../../experiments/track-ef/live-browser/native-history-response.json), [results](../../experiments/track-ef/live-browser/native-history-results.json), [desktop](../../experiments/track-ef/live-browser/native-mainnet-desktop.png), [mobile](../../experiments/track-ef/live-browser/native-mainnet-mobile.png). Later attempts for older outcome 67577 were unavailable; earlier successful research is not a guarantee of continuing availability.

**Verified public streaming:** testnet outcome 11074 exposed fresh, distinct source timestamps across shared tabs, with bid 0.53 and no ask. No price movement was observed; no midpoint was invented. [Actual observations](../../experiments/track-ef/live-browser/live-result.json) distinguish this from controlled moving prices. **Reported:** source candle volumes/trade counts are upstream observations, not independently authenticated executions. **Unverified:** production CDN behavior, complete archive coverage and general executable fee/precision/minimum rules.

Acceptance and lifecycle checkpoint: `dd9605f`. Hosted CI status and final delivery SHA are supplied by the PR checks and delivery response; local evidence alone is not a claim that hosted checks ran.

Draft review: [PR #7](https://github.com/Mutwiri-Mwenda/elysium-outcomes/pull/7), base `track-d/realtime-market-data`. Final fixture terminal and closed-owner race checks also passed after the UTC axis-label correction. Live mobile evidence uses a stable viewport capture to avoid full-page Chromium stitching artifacts during stream repaint; six-width full-page controlled captures cover the complete terminal. Hosted checks are attached to the exact PR head.
